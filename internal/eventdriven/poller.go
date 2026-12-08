package eventdriven

import (
	"context"
	"log/slog"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// 受け箱の 1 行
type inboxRow struct {
	subscriberID int16
	eventID      int64
}

// 前に読んだ行の、単位とイベント。単位を出すにはイベントを読む必要があるので、読んだ分を覚えて次の回に使い回す
type pendingEvent struct {
	key   workKey
	event eventstore.StoredEvent
}

// 受け箱を PollInterval ごとに読み、前に読んだときから増えた行があれば、その単位の受け箱の行をすべて積む。
// FullPollInterval ごとには、すべての単位を積む。起動時はすぐ、すべてを積む（止まっている間に入った行を拾うため）。
// 増えた行だけでなく単位の行をすべて積むのは、失敗して残った前のイベントを飛ばして後のイベントを当てないため（単位の中の順を保つ）。
// LISTEN/NOTIFY を使わないのは、DB を PostgreSQL に縛らないためと、commit のときの通知のキューのロックを無くすため。
// domain_events の id の読み位置で追わないのは、id が commit の順に並ばず、読み飛ばすため（受け箱は行が残る限り拾える）
func (h *Hub) poll(ctx context.Context) {
	var previous map[inboxRow]pendingEvent
	nextFull := time.Now()
	for {
		now := time.Now()
		full := !now.Before(nextFull)
		if full {
			nextFull = now.Add(h.options.FullPollInterval)
		}
		current, err := h.enqueueInbox(ctx, previous, full)
		if err != nil {
			if ctx.Err() == nil {
				// 安全網が黙って止まらないよう、失敗はログに出す
				slog.ErrorContext(ctx, "eventdriven: polling inbox failed", "error", err)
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

// 受け箱には処理していない行しか無いため、読む量は遅れの件数に比例する（イベントの総数によらない）。
// 購読者で絞らないのは、Sync が DB の購読者をこの Hub の登録とちょうど一致させているため
const findInboxQuery = `SELECT subscriber_id, event_id FROM event_subscriber_inbox`

// 読んだ行を返す。次に比べるのは今回読んだ行だけ（消えた行は覚えておかない）
func (h *Hub) enqueueInbox(ctx context.Context, previous map[inboxRow]pendingEvent, full bool) (map[inboxRow]pendingEvent, error) {
	rows, err := h.readInbox(ctx)
	if err != nil {
		return nil, err
	}
	current := make(map[inboxRow]pendingEvent, len(rows))
	var newRows []inboxRow
	for _, row := range rows {
		if pending, ok := previous[row]; ok {
			current[row] = pending
			continue
		}
		newRows = append(newRows, row)
	}
	dirty, err := h.resolveNewRows(ctx, newRows, current)
	if err != nil {
		return nil, err
	}
	var pendings []pendingEvent
	for _, pending := range current {
		if full || dirty[pending.key] {
			pendings = append(pendings, pending)
		}
	}
	h.scheduler.enqueue(pendings)
	return current, nil
}

func (h *Hub) readInbox(ctx context.Context) ([]inboxRow, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	result, err := exec.QueryContext(ctx, findInboxQuery)
	if err != nil {
		return nil, err
	}
	defer result.Close()
	var rows []inboxRow
	for result.Next() {
		var row inboxRow
		if err := result.Scan(&row.subscriberID, &row.eventID); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, result.Err()
}

// 増えた行のイベントを読んで単位を出し、current に足す。増えた行のある単位を返す。
// 単位を出せない行（登録の無い購読者・購読していない種別・取り出しの誤り）はログに出して積まない（行は受け箱に残る）
func (h *Hub) resolveNewRows(ctx context.Context, rows []inboxRow, current map[inboxRow]pendingEvent) (map[workKey]bool, error) {
	dirty := make(map[workKey]bool)
	if len(rows) == 0 {
		return dirty, nil
	}
	ids := make([]int64, 0, len(rows))
	seen := make(map[int64]bool, len(rows))
	for _, row := range rows {
		if !seen[row.eventID] {
			seen[row.eventID] = true
			ids = append(ids, row.eventID)
		}
	}
	loaded, err := h.loader.LoadByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	events := make(map[int64]eventstore.StoredEvent, len(loaded))
	for _, event := range loaded {
		events[event.ID] = event
	}
	for _, row := range rows {
		registered, ok := h.registered[row.subscriberID]
		event, found := events[row.eventID]
		if !ok || !found {
			slog.ErrorContext(ctx, "eventdriven: inbox row cannot be dispatched",
				"subscriber_id", row.subscriberID, "event_id", row.eventID, "registered", ok, "event_found", found)
			continue
		}
		unit, err := registered.unitOf(event.Event)
		if err != nil {
			slog.ErrorContext(ctx, "eventdriven: unit cannot be extracted",
				"subscriber_kind", registered.subscriber.Kind, "subscriber_name", registered.subscriber.Name, "event_id", row.eventID, "error", err)
			continue
		}
		key := workKey{subscriberID: row.subscriberID, unit: unit}
		current[row] = pendingEvent{key: key, event: event}
		dirty[key] = true
	}
	return dirty, nil
}
