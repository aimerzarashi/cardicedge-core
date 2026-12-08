package eventstore

import (
	"context"
	"fmt"

	"github.com/aarondl/sqlboiler/v4/queries/qm"
	"go.opentelemetry.io/otel/trace"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// 読む側（internal/eventdriven）に渡すイベント。受け箱の行を消すための id と、処理のログ・スパンが使う保存したときのトレースを添える
type StoredEvent struct {
	ID    int64
	Event domain.Event
	// 文字列ではなく SpanContext にするのは、読み出しの 1 か所で解釈し、使う側が OpenTelemetry の形式を知らずに済むようにするため
	SpanContext trace.SpanContext
}

// 渡した id のイベントを id の順に返す。無い id は飛ばす（受け箱の行はイベントを指す外部キーを持つので、ふだんは無い id は来ない）。
// 1 件でも読み戻せなければエラーにする（欠けたまま read model を書かないため）
func (s *Store) LoadByIDs(ctx context.Context, ids []int64) ([]StoredEvent, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := models.DomainEvents(
		models.DomainEventWhere.ID.IN(ids),
		qm.OrderBy(models.DomainEventColumns.ID),
	).All(ctx, exec)
	if err != nil {
		return nil, fmt.Errorf("eventstore: load events by id: %w", err)
	}
	events := make([]StoredEvent, 0, len(rows))
	for _, row := range rows {
		event, err := s.decode(row, domain.EventMeta{OccurredAt: row.OccurredAt})
		if err != nil {
			return nil, err
		}
		events = append(events, StoredEvent{ID: row.ID, Event: event, SpanContext: spanContextOf(row.Traceparent.String)})
	}
	return events, nil
}
