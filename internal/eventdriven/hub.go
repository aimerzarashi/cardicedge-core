package eventdriven

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
)

type Options struct {
	WorkerCount int
	// 受け箱を読み、前に読んだときから増えた行の単位を積む間隔。新しいイベントは、これで拾う
	PollInterval time.Duration
	// 受け箱の行を、前に読んだときと比べずにすべて積む間隔。残った行（失敗した単位・ほかの台が処理の途中で止まった行・
	// 投影を足したときに入れた行）は、これで拾う。PollInterval で毎回すべてを積まないのは、失敗し続ける投影の ERROR のログと、
	// 残ったポリシーの行のロックと失敗の記録の読み込みが、その間隔ごとに起きるため
	FullPollInterval time.Duration
	// ポリシーが失敗してから、やり直すまでの間隔。投影には使わない（投影は失敗の記録を持たず、受け箱の行が残るだけ）
	RetryInterval time.Duration
	// ポリシーが 1 つの単位で失敗できる回数。この回数に達すると、デッドレターとしてやり直さなくなる
	MaxFailures int
	// 処理のスパンを記録するプロバイダー。nil ならグローバル。テストが記録用のものを渡せるようにする
	// （グローバルを差し替えると、並行して動くほかのテストに影響するため）
	TracerProvider trace.TracerProvider
}

const tracerName = "gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"

// 受け箱の行が指すイベントを読む口（eventstore.Store が実装する）
type EventLoader interface {
	LoadByIDs(ctx context.Context, ids []int64) ([]eventstore.StoredEvent, error)
}

type Hub struct {
	registry   *domaindef.Registry
	loader     EventLoader
	options    Options
	tracer     trace.Tracer
	registered map[int16]*registered
	scheduler  *scheduler
	// 複数台で、1 つの単位を 1 台だけが処理するためのロック（lock.go）
	locks   unitLocks
	started atomic.Bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func NewHub(registry *domaindef.Registry, loader EventLoader, options Options) (*Hub, error) {
	var errs []error
	if options.WorkerCount < 1 {
		errs = append(errs, fmt.Errorf("WorkerCount must be at least 1: %d", options.WorkerCount))
	}
	if options.PollInterval <= 0 {
		errs = append(errs, fmt.Errorf("PollInterval must be positive: %s", options.PollInterval))
	}
	if options.FullPollInterval <= 0 {
		errs = append(errs, fmt.Errorf("FullPollInterval must be positive: %s", options.FullPollInterval))
	}
	if options.RetryInterval <= 0 {
		errs = append(errs, fmt.Errorf("RetryInterval must be positive: %s", options.RetryInterval))
	}
	if options.MaxFailures < 1 {
		errs = append(errs, fmt.Errorf("MaxFailures must be at least 1: %d", options.MaxFailures))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("eventdriven: %w", err)
	}
	provider := options.TracerProvider
	if provider == nil {
		provider = otel.GetTracerProvider()
	}
	return &Hub{
		registry:   registry,
		loader:     loader,
		options:    options,
		tracer:     provider.Tracer(tracerName),
		registered: make(map[int16]*registered),
		scheduler:  newScheduler(),
	}, nil
}

// 宣言・照合に誤りがあれば登録せずにエラーを返す。起動時に呼び、エラーなら起動を止める
func (h *Hub) RegisterProjection(projection Projection) error {
	subscriber := projection.Subscriber
	subscriber.Kind = KindProjection
	registered, err := newRegistered(h.registry, subscriber, projection.Subscriptions, projection.Apply != nil)
	if err != nil {
		return err
	}
	registered.apply = projection.Apply
	return h.register(registered)
}

func (h *Hub) RegisterPolicy(policy Policy) error {
	subscriber := policy.Subscriber
	subscriber.Kind = KindPolicy
	registered, err := newRegistered(h.registry, subscriber, policy.Subscriptions, policy.Handle != nil)
	if err != nil {
		return err
	}
	registered.handle = policy.Handle
	return h.register(registered)
}

func (h *Hub) register(sub *registered) error {
	// 動き出した後に足すと、ワーカーが registered を読むのと書き換えが重なるため
	if h.started.Load() {
		return fmt.Errorf("eventdriven: %s %q is registered after Start", sub.subscriber.Kind, sub.subscriber.Name)
	}
	for _, other := range h.registered {
		if other.subscriber.ID == sub.subscriber.ID || (other.subscriber.Kind == sub.subscriber.Kind && other.subscriber.Name == sub.subscriber.Name) {
			return fmt.Errorf("eventdriven: duplicate subscriber: id=%d, kind=%s, name=%s", sub.subscriber.ID, sub.subscriber.Kind, sub.subscriber.Name)
		}
	}
	h.registered[sub.subscriber.ID] = sub
	return nil
}

// ctx には rdb.WithDB で DB を載せる（ワーカーが取引を始めるのに使う）。投影・ポリシーはすべて Start の前に登録し、Sync する
func (h *Hub) Start(ctx context.Context) error {
	if !h.started.CompareAndSwap(false, true) {
		return errors.New("eventdriven: hub is already started")
	}
	ctx, h.cancel = context.WithCancel(ctx)
	for range h.options.WorkerCount {
		h.wg.Go(func() {
			h.work(ctx)
		})
	}
	h.wg.Go(func() {
		h.poll(ctx)
	})
	return nil
}

// 処理中の取引は ctx の取り消しで中断する（消せなかった受け箱の行は残り、次に起動したときに Poller が拾う。
// 最後まで待つと、cmd/app のシャットダウンの時間に収める工夫が要る）
func (h *Hub) Stop() {
	if h.cancel == nil {
		return
	}
	h.cancel()
	h.scheduler.close()
	h.wg.Wait()
	h.locks.close()
}

func (h *Hub) work(ctx context.Context) {
	for {
		key, events, ok := h.scheduler.next()
		if !ok {
			return
		}
		h.process(ctx, key, events)
	}
}

// 単位のイベントを id の順に処理する。失敗したら、その単位の後のイベントは処理しない（単位の中の順を保つため。
// 行は受け箱に残り、次に積まれたときに失敗したイベントからやり直す）
func (h *Hub) process(ctx context.Context, key workKey, events []eventstore.StoredEvent) {
	registered := h.registered[key.subscriberID]
	lock, acquired, err := h.locks.tryLock(ctx, key)
	if err != nil || !acquired {
		if err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "eventdriven: locking unit failed",
				"subscriber_kind", registered.subscriber.Kind, "subscriber_name", registered.subscriber.Name, "unit", key.unit.String(), "error", err)
		}
		h.scheduler.skip(key)
		return
	}
	defer h.scheduler.done(key)
	// 取り消された ctx でも外す（外せないと接続を捨てることになり、ほかの単位のロックまで外れるため）
	defer func() {
		if err := h.locks.unlock(context.WithoutCancel(ctx), lock); err != nil {
			slog.ErrorContext(ctx, "eventdriven: unlocking unit failed",
				"subscriber_kind", registered.subscriber.Kind, "subscriber_name", registered.subscriber.Name, "unit", key.unit.String(), "error", err)
		}
	}()
	if registered.subscriber.Kind == KindPolicy {
		err = h.runPolicy(ctx, key, registered, events)
	} else {
		err = h.project(ctx, key, registered, events)
	}
	if err != nil && ctx.Err() == nil {
		slog.ErrorContext(ctx, "eventdriven: subscriber failed",
			"subscriber_kind", registered.subscriber.Kind, "subscriber_name", registered.subscriber.Name, "unit", key.unit.String(), "error", err)
	}
}

// panic もエラーと同じ扱いにする（拾わないとプロセスごと落ち、ロックと単位の印も戻らない）
func callSafely(ctx context.Context, fn func(context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	return fn(ctx)
}

// イベントを処理したログ（購読者ごと・イベントごとに 1 行）。保存のログ（eventstore）と event_id でつなぐ。
// lag_ms（発生から処理が終わるまで）で、遅れを判断する。失敗の理由は、ここに error を重ねず ERROR・WARN のログに任せる
// （二重に出さないため。この行の result で、どのイベントが失敗したかだけを残す）
func (h *Hub) logProcessed(ctx context.Context, key workKey, registered *registered, event eventstore.StoredEvent, start time.Time, cause error) {
	result := "success"
	if cause != nil {
		result = "failure"
	}
	now := time.Now()
	// 処理のスパンの ctx ではなく保存したときのトレースを載せ、Loki で元の trace_id 1 つで引けるようにする。
	// 無効な SpanContext は何も変えないので、トレースが無いイベントは今のまま
	if event.SpanContext.IsValid() {
		ctx = trace.ContextWithRemoteSpanContext(ctx, event.SpanContext)
	}
	slog.InfoContext(ctx, "eventdriven: event processed",
		"subscriber_kind", registered.subscriber.Kind, "subscriber_name", registered.subscriber.Name,
		"event_id", event.ID, "event_type", event.Event.EventType().String(), "unit", key.unit.String(),
		"result", result, "duration_ms", now.Sub(start).Milliseconds(), "lag_ms", now.Sub(event.Event.GetMeta().OccurredAt).Milliseconds())
}

// 保存したときのトレースの子にする。投影もポリシーもイベントを 1 つずつ処理するので、親を 1 つに決められる。
// ポリシーはこの ctx でコマンドを動かすので、ポリシーが保存するイベントの traceparent もこのスパンを指す。
// 元のトレースが無いイベントはスパンにせず nil を返す（seed-master 等で Tempo の一覧が埋まるため）
func (h *Hub) startEventSpan(ctx context.Context, key workKey, registered *registered, event eventstore.StoredEvent) (context.Context, trace.Span) {
	if !event.SpanContext.IsValid() {
		return ctx, nil
	}
	return h.tracer.Start(trace.ContextWithRemoteSpanContext(ctx, event.SpanContext), string(registered.subscriber.Kind)+" "+registered.subscriber.Name,
		trace.WithSpanKind(trace.SpanKindConsumer), trace.WithAttributes(
			attribute.String("subscriber_kind", string(registered.subscriber.Kind)),
			attribute.String("subscriber_name", registered.subscriber.Name),
			attribute.Int64("event_id", event.ID),
			attribute.String("event_type", event.Event.EventType().String()),
			attribute.String("unit", key.unit.String()),
		))
}
