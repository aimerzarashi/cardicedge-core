package eventdriven_test

import (
	"context"
	"database/sql"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
)

// 購読者を足し・照合するので、ほかのテストの照合を崩さないよう、テストごとに複製した DB を使う
type fixture struct {
	ctx      context.Context
	db       *sql.DB
	dsn      string
	registry *domaindef.Registry
	store    *eventstore.Store
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db, dsn := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, operator.Types())
	require.NoError(t, err)
	// 投影が当てたものを、当てた取引の中で書いて残す表（当てた取引が戻れば消える）
	exec(t, ctx, `CREATE TABLE applied (seq BIGSERIAL PRIMARY KEY, subscriber_name TEXT NOT NULL, unit TEXT NOT NULL, event_type TEXT NOT NULL, position BIGINT NOT NULL)`)
	return fixture{ctx: ctx, db: db, dsn: dsn, registry: registry, store: store}
}

func exec(t *testing.T, ctx context.Context, query string, args ...any) {
	t.Helper()
	executor, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	_, execErr := executor.ExecContext(ctx, query, args...)
	require.NoError(t, execErr)
}

func queryStrings(t *testing.T, ctx context.Context, query string, args ...any) []string {
	t.Helper()
	executor, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	rows, err := executor.QueryContext(ctx, query, args...)
	require.NoError(t, err)
	defer rows.Close()
	values := []string{}
	for rows.Next() {
		var value string
		require.NoError(t, rows.Scan(&value))
		values = append(values, value)
	}
	require.NoError(t, rows.Err())
	return values
}

// オペレーターを登録してアカウントに紐づけ、OperatorRegisteredEvent・OperatorAccountLinkedEvent の 2 つを順に保存する
// （1 つの単位に 2 種類のイベントを並べるため）
func (f fixture) registerOperator(t *testing.T) operator.ID {
	t.Helper()
	return f.registerOperatorIn(t, f.ctx)
}

// ctx にトレースを載せると、保存したイベントがそのトレースを持つ
func (f fixture) registerOperatorIn(t *testing.T, ctx context.Context) operator.ID {
	t.Helper()
	operatorID, err := operator.NewID(rand.Int64N(1<<62) + 1)
	require.NoError(t, err)
	email, err := operator.NewEmail(uuid.NewString() + "@example.com")
	require.NoError(t, err)
	command := operator.RegisterCommand{OperatorID: operatorID, PublicID: uuid.New(), Email: email}
	readTags := slices.Concat(command.RevisionTags(), command.ReferenceTags())
	loaded, loadErr := f.store.Load(ctx, readTags...)
	require.NoError(t, loadErr)
	state, evolveErr := command.Evolve(loaded)
	require.NoError(t, evolveErr)
	events, decideErr := command.Decide(state, time.Now())
	require.NoError(t, decideErr)
	_, saveErr := f.store.Save(ctx, domain.NewSaveCondition(readTags, loaded, events), events)
	require.NoError(t, saveErr)
	f.linkAccount(t, ctx, email)
	return operatorID
}

func (f fixture) linkAccount(t *testing.T, ctx context.Context, email operator.Email) {
	t.Helper()
	issuer, err := operator.NewIssuer("https://issuer.example.com")
	require.NoError(t, err)
	subject, err := operator.NewSubject(uuid.NewString())
	require.NoError(t, err)
	account := operator.Account{Issuer: issuer, Subject: subject}
	command := operator.LinkAccountCommand{Account: account, Email: email}
	readTags := slices.Concat(command.RevisionTags(), command.ReferenceTags())
	loaded, loadErr := f.store.Load(ctx, readTags...)
	require.NoError(t, loadErr)
	state, evolveErr := command.Evolve(loaded)
	require.NoError(t, evolveErr)
	events, decideErr := command.Decide(state, time.Now())
	require.NoError(t, decideErr)
	_, saveErr := f.store.Save(ctx, domain.NewSaveCondition(readTags, loaded, events), events)
	require.NoError(t, saveErr)
}

func unitOf(operatorID operator.ID) eventdriven.Unit {
	return eventdriven.NewUnit(strconv.FormatInt(operatorID.Int64(), 10))
}

// 登録と紐づけの 2 つのイベントを、どちらもオペレーターの ID を単位にして購読する
func operatorSubscriptions() []eventdriven.Subscription {
	return []eventdriven.Subscription{
		eventdriven.On(func(event *operator.RegisteredEvent) eventdriven.Unit {
			return unitOf(event.OperatorID)
		}),
		eventdriven.On(func(event *operator.AccountLinkedEvent) eventdriven.Unit {
			return unitOf(event.OperatorID)
		}),
	}
}

func registeredOnly() []eventdriven.Subscription {
	return operatorSubscriptions()[:1]
}

// どのオペレーターのイベントも 1 つの単位にまとめる。オペレーターを登録し直すだけで、同じ単位にイベントを足せる。
// 単位がイベントより先に決まるので、ロックを先に取っておける
var sharedUnit = eventdriven.NewUnit("shared")

func sharedUnitSubscriptions() []eventdriven.Subscription {
	return []eventdriven.Subscription{
		eventdriven.On(func(*operator.RegisteredEvent) eventdriven.Unit {
			return sharedUnit
		}),
		eventdriven.On(func(*operator.AccountLinkedEvent) eventdriven.Unit {
			return sharedUnit
		}),
	}
}

// 当てたものを applied に書く投影。fail が true を返すイベントでは失敗する
func recordingProjection(id int16, name string, subscriptions []eventdriven.Subscription, fail func(domain.Event) bool) eventdriven.Projection {
	return eventdriven.Projection{
		Subscriber:    eventdriven.NewSubscriber(id, name),
		Subscriptions: subscriptions,
		Apply: func(ctx context.Context, position int64, event domain.Event) error {
			if fail != nil && fail(event) {
				return errFailed
			}
			executor, err := rdb.GetExecutor(ctx)
			if err != nil {
				return err
			}
			if _, err := executor.ExecContext(ctx, `INSERT INTO applied (subscriber_name, unit, event_type, position) VALUES ($1, $2, $3, $4)`,
				name, operatorIDOf(event), event.EventType().String(), position); err != nil {
				return err
			}
			return nil
		},
	}
}

func operatorIDOf(event domain.Event) string {
	switch e := event.(type) {
	case *operator.RegisteredEvent:
		return unitOf(e.OperatorID).String()
	case *operator.AccountLinkedEvent:
		return unitOf(e.OperatorID).String()
	}
	return ""
}

func isRegistered(event domain.Event) bool {
	_, ok := event.(*operator.RegisteredEvent)
	return ok
}

// ポリシーが受け取ったイベント 1 つ
type handled struct {
	operatorID string
	eventType  string
	at         time.Time
	// Handle の ctx のスパン
	span   trace.SpanContext
	failed bool
}

// 受け取ったイベントを順に覚えるポリシー。2 台の Hub に同じものを登録すれば、2 台を通した受け取りを数えられる
type policyRecorder struct {
	mu       sync.Mutex
	received []handled
	// 失敗させるイベント。nil なら失敗しない
	failWhen func(domain.Event) bool
	// 失敗させる残りの回数。負なら何度でも失敗する
	failRemaining atomic.Int32
	// Handle にかける時間（処理中に Poller が同じ単位を積む場面を作るため）
	delay time.Duration
}

func newPolicyRecorder() *policyRecorder {
	r := &policyRecorder{}
	r.failRemaining.Store(-1)
	return r
}

func (r *policyRecorder) policy(id int16, name string, subscriptions []eventdriven.Subscription) eventdriven.Policy {
	return eventdriven.Policy{
		Subscriber:    eventdriven.NewSubscriber(id, name),
		Subscriptions: subscriptions,
		Handle: func(ctx context.Context, event domain.Event) error {
			time.Sleep(r.delay)
			failed := r.failWhen != nil && r.failWhen(event) && r.failRemaining.Load() != 0
			if failed {
				r.failRemaining.Add(-1)
			}
			r.mu.Lock()
			r.received = append(r.received, handled{
				operatorID: operatorIDOf(event), eventType: event.EventType().String(),
				at: time.Now(), span: trace.SpanContextFromContext(ctx), failed: failed,
			})
			r.mu.Unlock()
			if failed {
				return errFailed
			}
			return nil
		},
	}
}

func (r *policyRecorder) all() []handled {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.received)
}

// そのオペレーターのイベントを受け取った順に、種別名で返す
func (r *policyRecorder) eventTypesOf(operatorID operator.ID) []string {
	types := []string{}
	for _, h := range r.all() {
		if h.operatorID == unitOf(operatorID).String() {
			types = append(types, h.eventType)
		}
	}
	return types
}

func testOptions() eventdriven.Options {
	return eventdriven.Options{
		WorkerCount:      2,
		PollInterval:     10 * time.Millisecond,
		FullPollInterval: 50 * time.Millisecond,
		RetryInterval:    time.Millisecond,
		MaxFailures:      2,
	}
}

// 処理のスパンを記録するプロバイダーを Options に入れる（グローバルを差し替えると、並行するほかのテストに響くため）
func withSpanRecorder(options eventdriven.Options) (eventdriven.Options, *tracetest.SpanRecorder) {
	recorder := tracetest.NewSpanRecorder()
	options.TracerProvider = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	return options, recorder
}

// 保存したときのトレースに見立てるスパン
func savedSpan() trace.SpanContext {
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		SpanID:     trace.SpanID{1, 2, 3, 4, 5, 6, 7, 8},
		TraceFlags: trace.FlagsSampled,
	})
}

func (f fixture) newHub(t *testing.T, options eventdriven.Options) *eventdriven.Hub {
	t.Helper()
	hub, err := eventdriven.NewHub(f.registry, f.store, options)
	require.NoError(t, err)
	return hub
}

func (f fixture) sync(hub *eventdriven.Hub) error {
	_, err := rdb.Transact(f.ctx, func(ctx context.Context) (struct{}, error) {
		return struct{}{}, hub.Sync(ctx)
	})
	return err
}

func (f fixture) start(t *testing.T, hub *eventdriven.Hub) {
	t.Helper()
	require.NoError(t, f.sync(hub))
	require.NoError(t, hub.Start(f.ctx))
	t.Cleanup(hub.Stop)
}

func (f fixture) inboxCount(t *testing.T, subscriberID int16) int {
	t.Helper()
	return len(queryStrings(t, f.ctx, `SELECT event_id::text FROM event_subscriber_inbox WHERE subscriber_id = $1`, subscriberID))
}

func (f fixture) failureCount(t *testing.T, subscriberID int16) int {
	t.Helper()
	counts := queryStrings(t, f.ctx, `SELECT failure_count::text FROM event_subscriber_failures WHERE subscriber_id = $1`, subscriberID)
	if len(counts) == 0 {
		return 0
	}
	count, err := strconv.Atoi(counts[0])
	require.NoError(t, err)
	return count
}

const waitFor = 5 * time.Second
const tick = 10 * time.Millisecond
