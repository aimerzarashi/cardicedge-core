package eventdriven

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/codes"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// イベントを 1 つずつ、受け箱の行を消すのと同じ取引で当てる。消せた行が無ければ（ほかの台・前の回が当て終えた）当てずに次へ進む。
// これで、ロックが外れた間に 2 台が同じ単位を処理しても、1 つのイベントは 1 回だけ当たる
func (h *Hub) project(ctx context.Context, key workKey, registered *registered, events []eventstore.StoredEvent) error {
	for _, event := range events {
		start := time.Now()
		eventCtx, span := h.startEventSpan(ctx, key, registered, event)
		applied, err := rdb.Transact(eventCtx, func(ctx context.Context) (bool, error) {
			removed, err := removeInbox(ctx, key.subscriberID, event.ID)
			if err != nil || !removed {
				return false, err
			}
			return true, callSafely(ctx, func(ctx context.Context) error {
				return registered.apply(ctx, event.ID, event.Event)
			})
		})
		// 確定（commit）の結果までスパンに含める
		if span != nil {
			if err != nil && ctx.Err() == nil {
				span.RecordError(err)
				span.SetStatus(codes.Error, err.Error())
			}
			span.End()
		}
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			h.logProcessed(ctx, key, registered, event, start, err)
			return err
		}
		if applied {
			h.logProcessed(ctx, key, registered, event, start, nil)
		}
	}
	return nil
}

// 消せたら true
func removeInbox(ctx context.Context, subscriberID int16, eventID int64) (bool, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return false, err
	}
	result, err := exec.ExecContext(ctx,
		`DELETE FROM event_subscriber_inbox WHERE subscriber_id = $1 AND event_id = $2`, subscriberID, eventID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}
