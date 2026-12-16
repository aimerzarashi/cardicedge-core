package grantdeck

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 配布デッキのイベントは、変える面のタグを付ける（登録は性能とライフサイクルの状態、枚数の変更は性能、公開・使用不可はライフサイクルの状態、
// 削除はそれらと名簿のタグ）。名前は名簿の事実（GrantDeckNameRegisteredEvent）なので持たない
type GrantDeckEvent interface {
	domain.Event
	isGrantDeckEvent()
}

// 空のデッキを作る（プリセットデッキから写して作る形は、プリセットデッキと一緒に無くした。core#223）
type GrantDeckRegisteredEvent struct {
	domain.EventMeta
	GrantDeckID            ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

var grantDeckRegisteredEventName = domain.NewEventName("GrantDeckRegisteredEvent")

func (*GrantDeckRegisteredEvent) isGrantDeckEvent() {}

func (e *GrantDeckRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckSpecTag(e.GrantDeckID), GrantDeckLifecycleTag(e.GrantDeckID)}
}

func (*GrantDeckRegisteredEvent) EventType() domain.EventName {
	return grantDeckRegisteredEventName
}

func (*GrantDeckRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変わった分だけを、カードの ID の順に持つ
type GrantDeckCardCountsChangedEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	Changes             []GrantDeckCardCountChange
	ChangedByOperatorID operator.ID
}

// Delta はイベントの中だけの値でほかの関数に渡さないので、型にしない
type GrantDeckCardCountChange struct {
	CardID card.ID
	Delta  int
}

var grantDeckCardCountsChangedEventName = domain.NewEventName("GrantDeckCardCountsChangedEvent")

func (*GrantDeckCardCountsChangedEvent) isGrantDeckEvent() {}

func (e *GrantDeckCardCountsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckSpecTag(e.GrantDeckID)}
}

func (*GrantDeckCardCountsChangedEvent) EventType() domain.EventName {
	return grantDeckCardCountsChangedEventName
}

func (*GrantDeckCardCountsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckCardCountsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckCardCountsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type GrantDeckPublishedEvent struct {
	domain.EventMeta
	GrantDeckID           ID
	PublishedByOperatorID operator.ID
}

var grantDeckPublishedEventName = domain.NewEventName("GrantDeckPublishedEvent")

func (*GrantDeckPublishedEvent) isGrantDeckEvent() {}

func (e *GrantDeckPublishedEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckLifecycleTag(e.GrantDeckID)}
}

func (*GrantDeckPublishedEvent) EventType() domain.EventName {
	return grantDeckPublishedEventName
}

func (*GrantDeckPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type GrantDeckRetiredEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	RetiredByOperatorID operator.ID
}

var grantDeckRetiredEventName = domain.NewEventName("GrantDeckRetiredEvent")

func (*GrantDeckRetiredEvent) isGrantDeckEvent() {}

func (e *GrantDeckRetiredEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckLifecycleTag(e.GrantDeckID)}
}

func (*GrantDeckRetiredEvent) EventType() domain.EventName {
	return grantDeckRetiredEventName
}

func (*GrantDeckRetiredEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、性能・ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type GrantDeckDeletedEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	Name                Name
	DeletedByOperatorID operator.ID
}

var grantDeckDeletedEventName = domain.NewEventName("GrantDeckDeletedEvent")

func (*GrantDeckDeletedEvent) isGrantDeckEvent() {}

func (e *GrantDeckDeletedEvent) Tags() []domain.Tag {
	return []domain.Tag{
		GrantDeckSpecTag(e.GrantDeckID),
		GrantDeckLifecycleTag(e.GrantDeckID),
		GrantDeckNameTag(e.Name),
		GrantDeckNameOwnerTag(e.GrantDeckID),
	}
}

func (*GrantDeckDeletedEvent) EventType() domain.EventName {
	return grantDeckDeletedEventName
}

func (*GrantDeckDeletedEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckDeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
