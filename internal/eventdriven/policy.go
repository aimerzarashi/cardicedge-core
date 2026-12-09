package eventdriven

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/lib/pq"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// 失敗の記録の回数が上限以上なら（デッドレター）、間隔が過ぎていなければ、何もしない。受け箱の行は残すので、
// 間隔が過ぎたあとに Poller が拾う。Handle が成功してから受け箱の行を消すので、少なくとも 1 回（消す前に落ちれば、もう 1 回動く）
func (h *Hub) runPolicy(ctx context.Context, key workKey, registered *registered, events []eventstore.StoredEvent) error {
	failure, err := readFailure(ctx, key)
	if err != nil {
		return err
	}
	if failure.found && (failure.count >= h.options.MaxFailures || failure.elapsed < h.options.RetryInterval) {
		return nil
	}
	remaining, err := remainingInInbox(ctx, key.subscriberID, events)
	if err != nil {
		return err
	}
	for _, event := range remaining {
		start := time.Now()
		eventCtx, span := h.startEventSpan(ctx, key, registered, event)
		err := handlePolicyEvent(eventCtx, key, registered, event)
		if ctx.Err() != nil {
			endSpan(span)
			return nil
		}
		if err != nil {
			if span != nil {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
			}
			h.logProcessed(ctx, key, registered, event, start, err)
			recordErr := h.recordFailure(eventCtx, key, registered, event, err)
			endSpan(span)
			return recordErr
		}
		endSpan(span)
		h.logProcessed(ctx, key, registered, event, start, nil)
	}
	if failure.found {
		return removeFailure(ctx, key)
	}
	return nil
}

// 行を消せなかった失敗も Handle の失敗と同じく記録する（行が残り、もう 1 回動くため）
func handlePolicyEvent(ctx context.Context, key workKey, registered *registered, event eventstore.StoredEvent) error {
	if err := callSafely(ctx, func(ctx context.Context) error {
		return registered.handle(ctx, event.Event)
	}); err != nil {
		return err
	}
	if _, err := removeInbox(ctx, key.subscriberID, event.ID); err != nil {
		return err
	}
	return nil
}

// 渡されたイベントのうち、受け箱の行がまだあるものだけを返す。渡されるのは Poller が読んだ時点の行なので、処理中に読まれた行
// （この台が処理し終えた・ほかの台が処理し終えた）も混ざる。投影は行を消せた取引だけが当てて 1 回に保つが、ポリシーは Handle を
// 取引に入れられない（コマンドが自分で取引を始める）ため、単位のロックを持った後に読み直して、済んだイベントを渡さない
func remainingInInbox(ctx context.Context, subscriberID int16, events []eventstore.StoredEvent) ([]eventstore.StoredEvent, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	rows, err := exec.QueryContext(ctx,
		`SELECT event_id FROM event_subscriber_inbox WHERE subscriber_id = $1 AND event_id = ANY($2)`, subscriberID, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	remaining := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		remaining[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(events, func(event eventstore.StoredEvent) bool {
		return !remaining[event.ID]
	}), nil
}

// 後のイベントは処理しない。待てば直る失敗がありうるため、上限に達するまでは ERROR にしない
func (h *Hub) recordFailure(ctx context.Context, key workKey, registered *registered, event eventstore.StoredEvent, cause error) error {
	count, err := incrementFailure(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to record policy failure (cause: %v): %w", cause, err)
	}
	attrs := []any{
		"subscriber_name", registered.subscriber.Name, "unit", key.unit.String(),
		"event_id", event.ID, "failure_count", count, "error", cause,
	}
	if count == h.options.MaxFailures {
		slog.ErrorContext(ctx, "eventdriven: policy became dead letter", attrs...)
		return nil
	}
	slog.WarnContext(ctx, "eventdriven: policy failed", attrs...)
	return nil
}

type failure struct {
	found   bool
	count   int
	elapsed time.Duration
}

// 経過は DB の時刻で数える（書いた時刻も DB の now() で、アプリと DB の時計のずれに左右されないため）
const readFailureQuery = `
	SELECT failure_count, EXTRACT(EPOCH FROM now() - last_failed_at)::float8
	FROM event_subscriber_failures
	WHERE subscriber_id = $1 AND unit = $2
`

func readFailure(ctx context.Context, key workKey) (failure, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return failure{}, err
	}
	var count int
	var seconds float64
	if err := exec.QueryRowContext(ctx, readFailureQuery, key.subscriberID, key.unit.String()).Scan(&count, &seconds); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return failure{}, nil
		}
		return failure{}, err
	}
	return failure{found: true, count: count, elapsed: time.Duration(seconds * float64(time.Second))}, nil
}

const incrementFailureQuery = `
	INSERT INTO event_subscriber_failures (subscriber_id, unit, failure_count, last_failed_at)
	VALUES ($1, $2, 1, now())
	ON CONFLICT (subscriber_id, unit) DO UPDATE
	SET failure_count = event_subscriber_failures.failure_count + 1, last_failed_at = EXCLUDED.last_failed_at
	RETURNING failure_count
`

func incrementFailure(ctx context.Context, key workKey) (int, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return 0, err
	}
	var count int
	if err := exec.QueryRowContext(ctx, incrementFailureQuery, key.subscriberID, key.unit.String()).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func removeFailure(ctx context.Context, key workKey) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	if _, err := exec.ExecContext(ctx,
		`DELETE FROM event_subscriber_failures WHERE subscriber_id = $1 AND unit = $2`, key.subscriberID, key.unit.String()); err != nil {
		return err
	}
	return nil
}

func endSpan(span trace.Span) {
	if span != nil {
		span.End()
	}
}
