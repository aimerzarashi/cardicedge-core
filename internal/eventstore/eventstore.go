package eventstore

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/aarondl/null/v8"
	"github.com/aarondl/sqlboiler/v4/boil"
	"github.com/aarondl/sqlboiler/v4/queries/qm"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

type Store struct {
	registry *domaindef.Registry
	decoders map[domain.EventName]domain.EventDecoder
}

// 読み戻しの作り方は、モジュールの宣言（Types()）から集める。イベントの種別名は全体で一意（名前にリソース名を含める）
func New(registry *domaindef.Registry, modules ...domain.ModuleTypes) (*Store, error) {
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, module := range modules {
		for _, eventType := range module.EventTypes {
			if _, ok := decoders[eventType.Name]; ok {
				return nil, fmt.Errorf("eventstore: duplicated event type %s", eventType.Name)
			}
			decoders[eventType.Name] = eventType.Decode
		}
	}
	return &Store{registry: registry, decoders: decoders}, nil
}

// 保存するタグの版の行
type tagVersion struct {
	tag       domain.Tag
	tagTypeID domaindef.TagTypeID
	version   int64
}

// イベントを保存したログ（1 イベント 1 行）。確定のあとに出す（取り消された保存を記録に残さないため）。
// InfoContext にするのは、OpenTelemetry の文脈を ctx に載せたときトレース ID が付くようにするため
func logSaved(ctx context.Context, eventID int64, event domain.Event) {
	tags := tagStrings(event.Tags())
	occurredAt := event.GetMeta().OccurredAt
	rdb.AfterCommit(ctx, func(ctx context.Context) {
		slog.InfoContext(ctx, "eventstore: event saved",
			"event_id", eventID, "event_type", event.EventType().String(),
			"tags", tags, "occurred_at", occurredAt)
	})
}

func tagStrings(tags []domain.Tag) []string {
	strs := make([]string, len(tags))
	for i, tag := range tags {
		strs[i] = tag.String()
	}
	return strs
}

// 呼ぶ側の取引があればそれに入る。版を振る決まりは domain.EventStore.Save
func (s *Store) Save(ctx context.Context, versions domain.Versions, events []domain.Event) error {
	next, err := s.nextTagVersions(versions, events)
	if err != nil {
		return err
	}
	_, err = rdb.Transact(ctx, func(ctx context.Context) (struct{}, error) {
		exec, err := rdb.GetExecutor(ctx)
		if err != nil {
			return struct{}{}, err
		}
		// 版の行をイベントより先に入れる。同じタグに同時に書く後の取引は、ここで先の取引の確定まで待ち、
		// 一意の制約の違反で戻る。やり直しのイベントの id は先の取引の確定の後に振られるので、同じタグの中で id の順と commit の順がそろう
		for _, tv := range next {
			row := &models.DomainTagVersion{TagTypeID: tv.tagTypeID.Int16(), Value: tv.tag.Value.String(), Version: tv.version}
			err := row.Insert(ctx, exec, boil.Infer())
			if rdb.IsUniqueViolation(err) {
				return struct{}{}, domain.ErrConflict
			}
			if err != nil {
				return struct{}{}, err
			}
		}
		traceparent := traceparentOf(ctx)
		for _, event := range events {
			if err := s.saveEvent(ctx, exec, event, traceparent); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// 書くイベントのタグを集め（同じ保存で同じタグは 1 行）、読んだ版＋1 を振る。
// 種類の id → 値の順に並べるのは、同じ 2 つのタグを 2 つの取引が逆の順に入れると、互いに待ってデッドロックになるため（README の「測ったこと」）
func (s *Store) nextTagVersions(versions domain.Versions, events []domain.Event) ([]tagVersion, error) {
	seen := map[domain.Tag]bool{}
	var next []tagVersion
	for _, event := range events {
		for _, tag := range event.Tags() {
			if seen[tag] {
				continue
			}
			seen[tag] = true
			version, ok := versions[tag]
			if !ok {
				return nil, fmt.Errorf("%w: %s %s", domain.ErrUnreadTag, tag.Type, tag.Value)
			}
			tagTypeID, err := s.registry.TagTypeID(tag.Type)
			if err != nil {
				return nil, err
			}
			next = append(next, tagVersion{tag: tag, tagTypeID: tagTypeID, version: version + 1})
		}
	}
	slices.SortFunc(next, func(a, b tagVersion) int {
		return cmp.Or(cmp.Compare(a.tagTypeID, b.tagTypeID), cmp.Compare(a.tag.Value, b.tag.Value))
	})
	return next, nil
}

func (s *Store) saveEvent(ctx context.Context, exec rdb.Executor, event domain.Event, traceparent string) error {
	meta := event.GetMeta()
	eventTypeID, err := s.registry.EventTypeID(event.EventType())
	if err != nil {
		return err
	}
	payload, err := domain.MarshalPayload(event)
	if err != nil {
		return err
	}
	row := &models.DomainEvent{
		EventTypeID:      eventTypeID.Int16(),
		EventTypeVersion: event.SchemaVersion(),
		Payload:          payload,
		// DB の現在時刻ではなく、イベントの発生時刻を残す
		OccurredAt: meta.OccurredAt,
		// 保存したときのトレース。payload（ドメインの事実）には入れない。無ければ NULL
		Traceparent: null.NewString(traceparent, traceparent != ""),
	}
	if err := row.Insert(ctx, exec, boil.Infer()); err != nil {
		return err
	}
	for _, tag := range event.Tags() {
		if err := s.saveEventTag(ctx, exec, row.ID, tag); err != nil {
			return err
		}
	}
	if _, err := exec.ExecContext(ctx, deliverQuery, row.ID, eventTypeID.Int16()); err != nil {
		return fmt.Errorf("eventstore: deliver event %d: %w", row.ID, err)
	}
	logSaved(ctx, row.ID, event)
	return nil
}

// 購読者の一覧を手元に持たず、DB の購読から引いて 1 つの文で入れる（購読を足した core と足す前の core が同時に動いても、どちらも同じ購読に届ける）。
// 追記と同じ取引で入れるのは、後から位置や時刻で拾うと、遅れて確定した小さい id を取りこぼすため（README の「読む側」）
const deliverQuery = `INSERT INTO event_subscriber_inbox (subscriber_id, event_id)
SELECT subscriber_id, $1 FROM event_subscriptions WHERE event_type_id = $2`

func (s *Store) saveEventTag(ctx context.Context, exec rdb.Executor, eventID int64, tag domain.Tag) error {
	tagTypeID, err := s.registry.TagTypeID(tag.Type)
	if err != nil {
		return err
	}
	row := &models.DomainEventTag{EventID: eventID, TagTypeID: tagTypeID.Int16(), Value: tag.Value.String()}
	return row.Insert(ctx, exec, boil.Infer())
}

// 種類の版の行が 1 つでもあれば、その種類のタグを持つイベントを一度は保存している。
// 版の行は消さないので、一度でも書いたかを答える（値を問わない読みは起動時の 1 回だけに使う決まり。README の「境界の決め方」）
func (s *Store) HasTagType(ctx context.Context, tagType domain.TagType) (bool, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return false, err
	}
	tagTypeID, err := s.registry.TagTypeID(tagType)
	if err != nil {
		return false, err
	}
	return models.DomainTagVersions(
		models.DomainTagVersionWhere.TagTypeID.EQ(tagTypeID.Int16()),
		qm.Limit(1),
	).Exists(ctx, exec)
}

// 渡したタグを持つイベントを、id の順に返す。
// 版を先に読むのは、イベントを読むまでの間にほかが書いても、Save で古い版として衝突させ、安全側に倒すため。
// 3 段（タグごとの版 → タグの行の event_id → その event_id のイベント）に分けて、どれも索引と主キーだけで読む。
// 1 つの文でイベントとタグを読む形は、イベントの数だけ副問い合わせが動くか、イベントを全件読む計画になり、対戦の 1,500 件で遅かった（README の「測ったこと」）
func (s *Store) Load(ctx context.Context, tags ...domain.Tag) (domain.Loaded, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return domain.Loaded{}, err
	}
	versions := domain.NewVersions()
	tagTypeIDs := make([]domaindef.TagTypeID, len(tags))
	for i, tag := range tags {
		tagTypeID, err := s.registry.TagTypeID(tag.Type)
		if err != nil {
			return domain.Loaded{}, err
		}
		tagTypeIDs[i] = tagTypeID
		version, err := latestVersion(ctx, exec, tagTypeID, tag)
		if err != nil {
			return domain.Loaded{}, err
		}
		versions[tag] = version
	}
	eventIDs, err := taggedEventIDs(ctx, exec, tagTypeIDs, tags)
	if err != nil {
		return domain.Loaded{}, err
	}
	if len(eventIDs) == 0 {
		return domain.Loaded{Versions: versions}, nil
	}
	rows, err := models.DomainEvents(
		models.DomainEventWhere.ID.IN(eventIDs),
		qm.OrderBy(models.DomainEventColumns.ID),
	).All(ctx, exec)
	if err != nil {
		return domain.Loaded{}, err
	}
	events := make([]domain.Event, 0, len(rows))
	for _, row := range rows {
		event, err := s.decode(row, domain.EventMeta{OccurredAt: row.OccurredAt})
		if err != nil {
			return domain.Loaded{}, err
		}
		events = append(events, event)
	}
	return domain.Loaded{Events: events, Versions: versions}, nil
}

// 一意の制約の索引 (tag_type_id, value, version) の端を引く。まだ誰も書いていなければ 0
func latestVersion(ctx context.Context, exec rdb.Executor, tagTypeID domaindef.TagTypeID, tag domain.Tag) (int64, error) {
	row, err := models.DomainTagVersions(
		models.DomainTagVersionWhere.TagTypeID.EQ(tagTypeID.Int16()),
		models.DomainTagVersionWhere.Value.EQ(tag.Value.String()),
		qm.OrderBy(models.DomainTagVersionColumns.Version+" DESC"),
		qm.Limit(1),
	).One(ctx, exec)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return row.Version, nil
}

// 索引 (tag_type_id, value, event_id) だけで読む。複数のタグに付いたイベントは 1 つにまとめる
func taggedEventIDs(ctx context.Context, exec rdb.Executor, tagTypeIDs []domaindef.TagTypeID, tags []domain.Tag) ([]int64, error) {
	seen := map[int64]bool{}
	var eventIDs []int64
	for i, tag := range tags {
		rows, err := models.DomainEventTags(
			qm.Select(models.DomainEventTagColumns.EventID),
			models.DomainEventTagWhere.TagTypeID.EQ(tagTypeIDs[i].Int16()),
			models.DomainEventTagWhere.Value.EQ(tag.Value.String()),
		).All(ctx, exec)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if !seen[row.EventID] {
				seen[row.EventID] = true
				eventIDs = append(eventIDs, row.EventID)
			}
		}
	}
	slices.Sort(eventIDs)
	return eventIDs, nil
}

func (s *Store) decode(row *models.DomainEvent, meta domain.EventMeta) (domain.Event, error) {
	name, err := s.registry.EventTypeName(domaindef.NewEventTypeID(row.EventTypeID))
	if err != nil {
		return nil, err
	}
	decode, ok := s.decoders[name]
	if !ok {
		return nil, fmt.Errorf("eventstore: no decoder for event type %s (event %d)", name, row.ID)
	}
	event, err := decode(meta, row.EventTypeVersion, row.Payload)
	if err != nil {
		return nil, fmt.Errorf("eventstore: decode event %d: %w", row.ID, err)
	}
	return event, nil
}
