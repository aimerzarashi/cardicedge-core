package eventstore

import (
	"cmp"
	"context"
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

// 保存するタグの行。何番目のイベントのものかを持ち、イベントを入れて id が決まってから入れる
type tagRow struct {
	eventIndex int
	tag        domain.Tag
	tagTypeID  domaindef.TagTypeID
	version    int64
}

// イベントを保存したログ（1 イベント 1 行）。確定のあとに出す（取り消された保存を記録に残さないため）。
// InfoContext にするのは、OpenTelemetry の文脈を ctx に載せたときトレース ID が付くようにするため
func logSaved(ctx context.Context, eventID int64, event domain.Event) {
	tags := tagStrings(event.WriteTags())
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
func (s *Store) Save(ctx context.Context, condition domain.SaveCondition, events []domain.Event) ([]domain.RecordedEvent, error) {
	recordedTags, rows, err := s.assignTagVersions(condition.Write, events)
	if err != nil {
		return nil, err
	}
	return rdb.Transact(ctx, func(ctx context.Context) ([]domain.RecordedEvent, error) {
		exec, err := rdb.GetExecutor(ctx)
		if err != nil {
			return nil, err
		}
		traceparent := traceparentOf(ctx)
		recorded := make([]domain.RecordedEvent, len(events))
		for i, event := range events {
			eventID, err := s.saveEvent(ctx, exec, event, traceparent)
			if err != nil {
				return nil, err
			}
			recorded[i] = domain.RecordedEvent{Position: eventID, Event: event, Tags: recordedTags[i]}
		}
		// 同じタグに同時に書く後の取引は、ここで先の取引の確定まで待ち、一意の制約の違反で戻る。
		// 成功する保存は、前の版を書いた保存の確定を読んでから id を取るので、同じタグの中で id の順と commit の順がそろう
		for _, row := range rows {
			inserted := &models.DomainEventTag{
				EventID: recorded[row.eventIndex].Position, TagTypeID: row.tagTypeID.Int16(), Value: row.tag.Value.String(), Version: row.version,
			}
			if err := inserted.Insert(ctx, exec, boil.Infer()); err != nil {
				if rdb.IsUniqueViolation(err) {
					return nil, domain.ErrConflict
				}
				return nil, err
			}
		}
		// 読むだけのタグは、書くタグの行を入れた後に確かめる。書くタグで先の取引を待った後に確かめるので、
		// 読んでから確定するまでの隙間が狭まる（隙間は残る。READ COMMITTED のまま、使う時点の確かめで整合を保つ。README の「読むタグ」）
		if err := s.verifyReadVersions(ctx, exec, condition.Read); err != nil {
			return nil, err
		}
		return recorded, nil
	})
}

// 読むだけのタグの版が、読んだ後に進んでいれば ErrConflict（呼ぶ側が読み直して判断し直す）
func (s *Store) verifyReadVersions(ctx context.Context, exec rdb.Executor, versions domain.Versions) error {
	for tag, version := range versions {
		tagTypeID, err := s.registry.TagTypeID(tag.Type)
		if err != nil {
			return err
		}
		advanced, err := models.DomainEventTags(
			models.DomainEventTagWhere.TagTypeID.EQ(tagTypeID.Int16()),
			models.DomainEventTagWhere.Value.EQ(tag.Value.String()),
			models.DomainEventTagWhere.Version.GT(version),
		).Exists(ctx, exec)
		if err != nil {
			return err
		}
		if advanced {
			return domain.ErrConflict
		}
	}
	return nil
}

// 書くイベントのタグに、読んだ最後の版から 1 つずつ版を振る（同じ保存で同じタグのイベントが 2 つあれば、続けて 2 つ進む）。
// 行は種類の id → 値 → 版の順に並べる。同じ 2 つのタグを 2 つの取引が逆の順に入れると、互いに待ってデッドロックになるため（README の「測ったこと」）
func (s *Store) assignTagVersions(versions domain.Versions, events []domain.Event) ([][]domain.RecordedTag, []tagRow, error) {
	last := map[domain.Tag]int64{}
	recordedTags := make([][]domain.RecordedTag, len(events))
	var rows []tagRow
	for i, event := range events {
		for _, tag := range event.WriteTags() {
			version, ok := last[tag]
			if !ok {
				version, ok = versions[tag]
				if !ok {
					return nil, nil, fmt.Errorf("%w: %s %s", domain.ErrUnreadTag, tag.Type, tag.Value)
				}
			}
			version++
			last[tag] = version
			tagTypeID, err := s.registry.TagTypeID(tag.Type)
			if err != nil {
				return nil, nil, err
			}
			recordedTags[i] = append(recordedTags[i], domain.RecordedTag{Tag: tag, Version: version})
			rows = append(rows, tagRow{eventIndex: i, tag: tag, tagTypeID: tagTypeID, version: version})
		}
	}
	slices.SortFunc(rows, func(a, b tagRow) int {
		return cmp.Or(cmp.Compare(a.tagTypeID, b.tagTypeID), cmp.Compare(a.tag.Value, b.tag.Value), cmp.Compare(a.version, b.version))
	})
	return recordedTags, rows, nil
}

func (s *Store) saveEvent(ctx context.Context, exec rdb.Executor, event domain.Event, traceparent string) (int64, error) {
	meta := event.GetMeta()
	eventTypeID, err := s.registry.EventTypeID(event.EventType())
	if err != nil {
		return 0, err
	}
	payload, err := domain.MarshalPayload(event)
	if err != nil {
		return 0, err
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
		return 0, err
	}
	if _, err := exec.ExecContext(ctx, deliverQuery, row.ID, eventTypeID.Int16()); err != nil {
		return 0, fmt.Errorf("eventstore: deliver event %d: %w", row.ID, err)
	}
	logSaved(ctx, row.ID, event)
	return row.ID, nil
}

// 購読者の一覧を手元に持たず、DB の購読から引いて 1 つの文で入れる（購読を足した core と足す前の core が同時に動いても、どちらも同じ購読に届ける）。
// 追記と同じ取引で入れるのは、後から位置や時刻で拾うと、遅れて確定した小さい id を取りこぼすため（README の「読む側」）
const deliverQuery = `INSERT INTO event_subscriber_inbox (subscriber_id, event_id)
SELECT subscriber_id, $1 FROM event_subscriptions WHERE event_type_id = $2`

// 種類のタグの行が 1 つでもあれば、その種類のタグを持つイベントを一度は保存している。
// タグの行は消さないので、一度でも書いたかを答える（値を問わない読みは起動時の 1 回だけに使う決まり。README の「境界の決め方」）
func (s *Store) HasTagType(ctx context.Context, tagType domain.TagType) (bool, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return false, err
	}
	tagTypeID, err := s.registry.TagTypeID(tagType)
	if err != nil {
		return false, err
	}
	return models.DomainEventTags(
		models.DomainEventTagWhere.TagTypeID.EQ(tagTypeID.Int16()),
		qm.Limit(1),
	).Exists(ctx, exec)
}

// 渡したタグを持つイベントを、id の順に返す。
// 3 段（タグの行の event_id → その event_id のイベント → そのイベントのタグの行）に分けて、どれも索引と主キーだけで読む。
// 1 つの文でイベントとタグを読む形は、イベントの数だけ副問い合わせが動くか、イベントを全件読む計画になり、対戦の 1,500 件で遅かった（README の「測ったこと」）。
// 段の間にほかが書いても、読んだイベントの最後の版は古いままなので、Save で衝突して安全側に倒れる
func (s *Store) Load(ctx context.Context, tags ...domain.Tag) ([]domain.RecordedEvent, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	eventIDs, err := s.taggedEventIDs(ctx, exec, tags)
	if err != nil {
		return nil, err
	}
	if len(eventIDs) == 0 {
		return nil, nil
	}
	rows, err := models.DomainEvents(
		models.DomainEventWhere.ID.IN(eventIDs),
		qm.OrderBy(models.DomainEventColumns.ID),
	).All(ctx, exec)
	if err != nil {
		return nil, err
	}
	versions, err := tagVersionsOf(ctx, exec, eventIDs)
	if err != nil {
		return nil, err
	}
	recorded := make([]domain.RecordedEvent, 0, len(rows))
	for _, row := range rows {
		event, err := s.decode(row, domain.EventMeta{OccurredAt: row.OccurredAt})
		if err != nil {
			return nil, err
		}
		recordedTags, err := s.recordedTagsOf(row.ID, event, versions)
		if err != nil {
			return nil, err
		}
		recorded = append(recorded, domain.RecordedEvent{Position: row.ID, Event: event, Tags: recordedTags})
	}
	return recorded, nil
}

// 一意の制約の索引 (tag_type_id, value, version) の先頭の 2 列で読む。複数のタグに付いたイベントは 1 つにまとめる
func (s *Store) taggedEventIDs(ctx context.Context, exec rdb.Executor, tags []domain.Tag) ([]int64, error) {
	seen := map[int64]bool{}
	var eventIDs []int64
	for _, tag := range tags {
		tagTypeID, err := s.registry.TagTypeID(tag.Type)
		if err != nil {
			return nil, err
		}
		rows, err := models.DomainEventTags(
			qm.Select(models.DomainEventTagColumns.EventID),
			models.DomainEventTagWhere.TagTypeID.EQ(tagTypeID.Int16()),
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

type eventTagKey struct {
	eventID   int64
	tagTypeID int16
	value     string
}

// 読んだイベントに付いたタグの行を、読んだタグ以外のものも含めて主キーで読む
func tagVersionsOf(ctx context.Context, exec rdb.Executor, eventIDs []int64) (map[eventTagKey]int64, error) {
	rows, err := models.DomainEventTags(models.DomainEventTagWhere.EventID.IN(eventIDs)).All(ctx, exec)
	if err != nil {
		return nil, err
	}
	versions := make(map[eventTagKey]int64, len(rows))
	for _, row := range rows {
		versions[eventTagKey{eventID: row.EventID, tagTypeID: row.TagTypeID, value: row.Value}] = row.Version
	}
	return versions, nil
}

// タグはイベントの型が中身から決めるので、イベントの Tags() と保存したタグの行は一致する。行が無いのは壊れた記録
func (s *Store) recordedTagsOf(eventID int64, event domain.Event, versions map[eventTagKey]int64) ([]domain.RecordedTag, error) {
	tags := event.WriteTags()
	recorded := make([]domain.RecordedTag, 0, len(tags))
	for _, tag := range tags {
		tagTypeID, err := s.registry.TagTypeID(tag.Type)
		if err != nil {
			return nil, err
		}
		version, ok := versions[eventTagKey{eventID: eventID, tagTypeID: tagTypeID.Int16(), value: tag.Value.String()}]
		if !ok {
			return nil, fmt.Errorf("eventstore: event %d has no tag row for %s", eventID, tag)
		}
		recorded = append(recorded, domain.RecordedTag{Tag: tag, Version: version})
	}
	return recorded, nil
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
