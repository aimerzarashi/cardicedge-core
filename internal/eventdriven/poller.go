package eventdriven

import (
	"context"
	"log/slog"
	"time"

	"github.com/lib/pq"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// やることの表を PollInterval ごとに読み、前に読んだ行（キー → 版）と比べて、増えた行と版が上がった行だけを積む。
// FullPollInterval ごとには比べずにすべてを積む。起動時はすぐ、すべてを積む（止まっている間に入った行を拾うため）。
// LISTEN/NOTIFY を使わないのは、DB を PostgreSQL に縛らないためと、commit のときの通知のキューのロックを無くすため（core#198）。
// 新しいイベントを domain_events の id や行の時刻の読み位置で追わないのは、id・時刻が commit の順に並ばず、読み飛ばすため
// （rollback・ON CONFLICT DO NOTHING でも id が使われ、穴もふつうに起きる。参照の api で実際に取りこぼした）
func (h *Hub) poll(ctx context.Context) {
	var previous map[workKey]int64
	nextFull := time.Now()
	for {
		now := time.Now()
		full := !now.Before(nextFull)
		if full {
			nextFull = now.Add(h.options.FullPollInterval)
		}
		current, err := h.enqueuePending(ctx, previous, full)
		if err != nil {
			if ctx.Err() == nil {
				// 安全網が黙って止まらないよう、失敗はログに出す（参照の api はコメントに反して捨てている）
				slog.ErrorContext(ctx, "eventdriven: polling pending subscribers failed", "error", err)
			}
		} else {
			previous = current
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(h.options.PollInterval):
		}
	}
}

// やることの表には遅れている集約しか無いため、読む量は遅れの件数に比例する（イベントの総数によらない）。主キーの先頭が subscriber_id なので、
// 索引だけで引ける。件数に上限を付けないのは、毎回同じ順で先頭から取ると、失敗し続ける行が先頭にあるとき後ろの行が拾われないため
const findPendingQuery = `
	SELECT subscriber_id, entity_type_id, entity_id, version
	FROM event_subscriber_pending
	WHERE subscriber_id = ANY($1)
`

// 読んだ行をキー → 版で返す。次に比べるのは今回読んだ行だけ（消えた行は覚えておかない。消えた後に入り直した行は、版によらず増えた行になる）
func (h *Hub) enqueuePending(ctx context.Context, previous map[workKey]int64, full bool) (map[workKey]int64, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	subscriberIDs := make([]int64, 0, len(h.registered))
	for id := range h.registered {
		subscriberIDs = append(subscriberIDs, int64(id))
	}
	rows, err := exec.QueryContext(ctx, findPendingQuery, pq.Array(subscriberIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	current := make(map[workKey]int64, len(previous))
	for rows.Next() {
		var subscriberID, entityTypeID int16
		var entityID, version int64
		if err := rows.Scan(&subscriberID, &entityTypeID, &entityID, &version); err != nil {
			return nil, err
		}
		key := workKey{subscriberID: subscriberID, entityTypeID: domaindef.NewEntityTypeID(entityTypeID), entityID: entityID}
		current[key] = version
		if seen, ok := previous[key]; full || !ok || version > seen {
			h.scheduler.enqueue(key)
		}
	}
	return current, rows.Err()
}
