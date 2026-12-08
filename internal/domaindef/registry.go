package domaindef

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

// Registry は domain_entity_types・domain_tag_types・domain_event_types の name と id の対応。
// パッケージの変数にせず、Load の結果を identifier・eventstore に渡すのは、読み込み忘れをコンパイル時にわかるようにし、
// 依存を引数に表すため。起動後は読み取り専用のため錠を持たない
type Registry struct {
	entityTypeIDs  map[domain.EntityType]EntityTypeID
	tagTypeIDs     map[domain.TagType]TagTypeID
	eventTypeIDs   map[domain.EventName]EventTypeID
	eventTypeNames map[EventTypeID]domain.EventName
}

// どれも DB では SMALLINT だが、型を分けて取り違えをコンパイルで止める
type (
	EntityTypeID int16
	TagTypeID    int16
	EventTypeID  int16
)

func (id EntityTypeID) Int16() int16 {
	return int16(id)
}

func (id TagTypeID) Int16() int16 {
	return int16(id)
}

func (id EventTypeID) Int16() int16 {
	return int16(id)
}

// domain_event_tags から読んだ値を型にする（読み込むときだけ使う）
func NewTagTypeID(value int16) TagTypeID {
	return TagTypeID(value)
}

// domain_events から読んだ値を型にする（読み込むときだけ使う）
func NewEventTypeID(value int16) EventTypeID {
	return EventTypeID(value)
}

func Load(ctx context.Context) (*Registry, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	entityTypes, err := models.DomainEntityTypes().All(ctx, exec)
	if err != nil {
		return nil, fmt.Errorf("failed to load domain_entity_types: %w", err)
	}
	tagTypes, err := models.DomainTagTypes().All(ctx, exec)
	if err != nil {
		return nil, fmt.Errorf("failed to load domain_tag_types: %w", err)
	}
	eventTypes, err := models.DomainEventTypes().All(ctx, exec)
	if err != nil {
		return nil, fmt.Errorf("failed to load domain_event_types: %w", err)
	}
	r := &Registry{
		entityTypeIDs:  map[domain.EntityType]EntityTypeID{},
		tagTypeIDs:     map[domain.TagType]TagTypeID{},
		eventTypeIDs:   map[domain.EventName]EventTypeID{},
		eventTypeNames: map[EventTypeID]domain.EventName{},
	}
	for _, row := range entityTypes {
		r.entityTypeIDs[domain.NewEntityType(row.Name)] = EntityTypeID(row.ID)
	}
	for _, row := range tagTypes {
		r.tagTypeIDs[domain.NewTagType(row.Name)] = TagTypeID(row.ID)
	}
	for _, row := range eventTypes {
		r.eventTypeIDs[domain.NewEventName(row.Name)] = EventTypeID(row.ID)
		r.eventTypeNames[EventTypeID(row.ID)] = domain.NewEventName(row.Name)
	}
	return r, nil
}

func (r *Registry) EntityTypeID(name domain.EntityType) (EntityTypeID, error) {
	id, ok := r.entityTypeIDs[name]
	if !ok {
		return 0, fmt.Errorf("entity type not found: %s", name)
	}
	return id, nil
}

func (r *Registry) TagTypeID(tagType domain.TagType) (TagTypeID, error) {
	id, ok := r.tagTypeIDs[tagType]
	if !ok {
		return 0, fmt.Errorf("tag type not found: %s", tagType)
	}
	return id, nil
}

func (r *Registry) EventTypeID(name domain.EventName) (EventTypeID, error) {
	id, ok := r.eventTypeIDs[name]
	if !ok {
		return 0, fmt.Errorf("event type not found: %s", name)
	}
	return id, nil
}

func (r *Registry) EventTypeName(id EventTypeID) (domain.EventName, error) {
	name, ok := r.eventTypeNames[id]
	if !ok {
		return "", fmt.Errorf("event type id not found: %d", id)
	}
	return name, nil
}

// アプリケーションの起動時に呼ぶ。コードの宣言と DB が両方向で一致するかを確かめる。コード → DB の食い違い
// （マイグレーション・一覧の足し忘れ・名前の食い違い）は、使うときに初めて失敗するため。DB → コードの食い違い
// （コードの足し忘れ・型を消した・名前を変えた）は、過去のイベントを読むときや、種別を引くときに初めて失敗するため（core#20）
func (r *Registry) Verify(modules ...domain.ModuleTypes) error {
	var entityTypes, tagTypes, eventTypes []string
	for _, module := range modules {
		for _, entityType := range module.EntityTypes {
			entityTypes = append(entityTypes, entityType.String())
		}
		for _, tagType := range module.TagTypes {
			tagTypes = append(tagTypes, tagType.String())
		}
		for _, eventType := range module.EventTypes {
			eventTypes = append(eventTypes, eventType.Name.String())
		}
	}
	return errors.Join(
		verifyNames("domain_entity_types", "entity type", entityTypes, namesOf(r.entityTypeIDs)),
		verifyNames("domain_tag_types", "tag type", tagTypes, tagTypeNames(r.tagTypeIDs)),
		verifyNames("domain_event_types", "event type", eventTypes, namesOf(r.eventTypeIDs)),
	)
}

// TagType は名前を外に見せない構造体なので、namesOf（~string のキー）に渡せない
func tagTypeNames(m map[domain.TagType]TagTypeID) map[string]bool {
	names := make(map[string]bool, len(m))
	for tagType := range m {
		names[tagType.String()] = true
	}
	return names
}

func namesOf[K ~string, V any](m map[K]V) map[string]bool {
	names := make(map[string]bool, len(m))
	for name := range m {
		names[string(name)] = true
	}
	return names
}

func verifyNames(table, kind string, declared []string, inDB map[string]bool) error {
	declaredSet := make(map[string]bool, len(declared))
	var errs []error
	for _, name := range declared {
		declaredSet[name] = true
		if !inDB[name] {
			errs = append(errs, fmt.Errorf("%s is not in %s: %s", kind, table, name))
		}
	}
	for _, name := range sortedKeys(inDB) {
		if !declaredSet[name] {
			errs = append(errs, fmt.Errorf("%s has a %s not declared in code: %s", table, kind, name))
		}
	}
	return errors.Join(errs...)
}

// 誤りの並びを毎回同じにする（map の順は決まらないため）
func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	return slices.Sorted(maps.Keys(m))
}
