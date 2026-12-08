package eventdriven

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// 登録した投影・ポリシーを正として、DB の購読者・購読をそれに合わせる。
// 購読者は無ければ足し、DB の行が登録とちょうど一致しなければ（同じ id で名前が違う・登録していない購読者の行がある）
// エラーを返す（消さない。受け箱・失敗の記録も消えるため）。購読（購読者 × イベントの種別）は登録に合わせて足し・消す。
// 投影が足した購読には、すでにあるその種別のイベントを受け箱に入れる（入れないと、後から足した read model に過去の分が入らない）。
// ポリシーには入れない（今から先のイベントだけを処理する。過去の分を流すと、済んだ方針をもう一度動かすため）。
// 起動時に、投影・ポリシーをすべて登録した後・Start の前に、合わせる取引の中で呼ぶ
func (h *Hub) Sync(ctx context.Context) error {
	if h.started.Load() {
		return errors.New("eventdriven: Sync is called after Start")
	}
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	ids := make([]int16, 0, len(h.registered))
	for id := range h.registered {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		subscriber := h.registered[id].subscriber
		if _, err := exec.ExecContext(ctx, `INSERT INTO event_subscribers (id, kind, name) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			subscriber.ID, string(subscriber.Kind), subscriber.Name); err != nil {
			return fmt.Errorf("eventdriven: add event_subscribers: %w", err)
		}
	}
	if err := h.verifySubscribers(ctx, exec); err != nil {
		return err
	}
	for _, id := range ids {
		if err := syncSubscriptions(ctx, exec, h.registered[id]); err != nil {
			return err
		}
	}
	return nil
}

// 行を「id: kind/name」の文字列にして、両方向に比べる
func (h *Hub) verifySubscribers(ctx context.Context, exec rdb.Executor) error {
	declared := make([]string, 0, len(h.registered))
	for _, registered := range h.registered {
		declared = append(declared, fmt.Sprintf("%d: %s/%s", registered.subscriber.ID, registered.subscriber.Kind, registered.subscriber.Name))
	}
	inDB, err := queryStrings(ctx, exec, `SELECT id || ': ' || kind || '/' || name FROM event_subscribers`)
	if err != nil {
		return fmt.Errorf("eventdriven: read event_subscribers: %w", err)
	}
	var errs []error
	for _, row := range sortedDiff(declared, inDB) {
		errs = append(errs, fmt.Errorf("subscriber is not in event_subscribers: %s", row))
	}
	for _, row := range sortedDiff(inDB, declared) {
		errs = append(errs, fmt.Errorf("event_subscribers has a subscriber not registered in code: %s", row))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("eventdriven: %w", err)
	}
	return nil
}

func syncSubscriptions(ctx context.Context, exec rdb.Executor, registered *registered) error {
	subscriberID := registered.subscriber.ID
	inDB, err := subscriptionsInDB(ctx, exec, subscriberID)
	if err != nil {
		return err
	}
	for _, eventTypeID := range registered.eventTypeIDs {
		if slices.Contains(inDB, eventTypeID) {
			continue
		}
		if _, err := exec.ExecContext(ctx, `INSERT INTO event_subscriptions (subscriber_id, event_type_id) VALUES ($1, $2)`,
			subscriberID, eventTypeID.Int16()); err != nil {
			return fmt.Errorf("eventdriven: add event_subscriptions: %w", err)
		}
		if registered.subscriber.Kind != KindProjection {
			continue
		}
		if _, err := exec.ExecContext(ctx, backfillInboxQuery, subscriberID, eventTypeID.Int16()); err != nil {
			return fmt.Errorf("eventdriven: backfill event_subscriber_inbox: %w", err)
		}
	}
	removed := false
	for _, eventTypeID := range inDB {
		if slices.Contains(registered.eventTypeIDs, eventTypeID) {
			continue
		}
		removed = true
		for _, query := range removeSubscriptionQueries {
			if _, err := exec.ExecContext(ctx, query, subscriberID, eventTypeID.Int16()); err != nil {
				return fmt.Errorf("eventdriven: remove subscription: %w", err)
			}
		}
	}
	// 失敗の記録は単位ごとで種別を持たないため、やめた種別の分だけを選べない。残すと、やめた種別で上限に達した単位が、
	// 残った種別のイベントでもデッドレターのまま止まるため、すべて消して数え直す
	if removed {
		if _, err := exec.ExecContext(ctx, `DELETE FROM event_subscriber_failures WHERE subscriber_id = $1`, subscriberID); err != nil {
			return fmt.Errorf("eventdriven: remove event_subscriber_failures: %w", err)
		}
	}
	return nil
}

// 購読を足した後に保存されたイベントは、保存が受け箱に入れる。その分と重ならないよう、もう入っている行は飛ばす
const backfillInboxQuery = `
	INSERT INTO event_subscriber_inbox (subscriber_id, event_id)
	SELECT $1, e.id FROM domain_events e
	WHERE e.event_type_id = $2
	  AND NOT EXISTS (SELECT 1 FROM event_subscriber_inbox i WHERE i.subscriber_id = $1 AND i.event_id = e.id)
`

// 受け箱を残すと、購読をやめた種別の行を Poller が拾い、単位を出せずにログを出し続けるため、一緒に消す
var removeSubscriptionQueries = []string{
	`DELETE FROM event_subscriber_inbox WHERE subscriber_id = $1 AND event_id IN (SELECT id FROM domain_events WHERE event_type_id = $2)`,
	`DELETE FROM event_subscriptions WHERE subscriber_id = $1 AND event_type_id = $2`,
}

func subscriptionsInDB(ctx context.Context, exec rdb.Executor, subscriberID int16) ([]domaindef.EventTypeID, error) {
	rows, err := exec.QueryContext(ctx, `SELECT event_type_id FROM event_subscriptions WHERE subscriber_id = $1 ORDER BY event_type_id`, subscriberID)
	if err != nil {
		return nil, fmt.Errorf("eventdriven: read event_subscriptions: %w", err)
	}
	defer rows.Close()
	var eventTypeIDs []domaindef.EventTypeID
	for rows.Next() {
		var eventTypeID int16
		if err := rows.Scan(&eventTypeID); err != nil {
			return nil, err
		}
		eventTypeIDs = append(eventTypeIDs, domaindef.NewEventTypeID(eventTypeID))
	}
	return eventTypeIDs, rows.Err()
}

func queryStrings(ctx context.Context, exec rdb.Executor, query string) ([]string, error) {
	rows, err := exec.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

// a にあって b に無いものを、並べて返す（誤りの並びを毎回同じにするため）
func sortedDiff(a, b []string) []string {
	var diff []string
	for _, value := range a {
		if !slices.Contains(b, value) {
			diff = append(diff, value)
		}
	}
	slices.Sort(diff)
	return diff
}
