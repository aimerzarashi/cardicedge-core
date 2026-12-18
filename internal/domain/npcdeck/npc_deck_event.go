package npcdeck

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// NPC のデッキのイベントは、変える面のタグを付ける（登録は性能とライフサイクルの状態、枚数の変更は性能、公開・使用不可はライフサイクルの状態、
// 削除はそれらと名簿のタグ）。名前は名簿の事実（NPCDeckNameRegisteredEvent）なので持たない
type NPCDeckEvent interface {
	domain.Event
	isNPCDeckEvent()
}

// 空のデッキを作る（プリセットデッキから写して作る形は、プリセットデッキと一緒に無くした。core#223）
type NPCDeckRegisteredEvent struct {
	domain.EventMeta
	NPCDeckID              ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

var npcDeckRegisteredEventName = domain.NewEventName("NPCDeckRegisteredEvent")

func (*NPCDeckRegisteredEvent) isNPCDeckEvent() {}

func (e *NPCDeckRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCDeckSpecTag(e.NPCDeckID), NPCDeckLifecycleTag(e.NPCDeckID)}
}

func (*NPCDeckRegisteredEvent) EventType() domain.EventName {
	return npcDeckRegisteredEventName
}

func (*NPCDeckRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCDeckRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変わった分だけを、カードの ID の順に持つ
type NPCDeckCardCountsChangedEvent struct {
	domain.EventMeta
	NPCDeckID           ID
	Changes             []NPCDeckCardCountChange
	ChangedByOperatorID operator.ID
}

// Delta はイベントの中だけの値でほかの関数に渡さないので、型にしない
type NPCDeckCardCountChange struct {
	CardID card.ID
	Delta  int
}

var npcDeckCardCountsChangedEventName = domain.NewEventName("NPCDeckCardCountsChangedEvent")

func (*NPCDeckCardCountsChangedEvent) isNPCDeckEvent() {}

func (e *NPCDeckCardCountsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCDeckSpecTag(e.NPCDeckID)}
}

func (*NPCDeckCardCountsChangedEvent) EventType() domain.EventName {
	return npcDeckCardCountsChangedEventName
}

func (*NPCDeckCardCountsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckCardCountsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCDeckCardCountsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type NPCDeckPublishedEvent struct {
	domain.EventMeta
	NPCDeckID             ID
	PublishedByOperatorID operator.ID
}

var npcDeckPublishedEventName = domain.NewEventName("NPCDeckPublishedEvent")

func (*NPCDeckPublishedEvent) isNPCDeckEvent() {}

func (e *NPCDeckPublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCDeckLifecycleTag(e.NPCDeckID)}
}

func (*NPCDeckPublishedEvent) EventType() domain.EventName {
	return npcDeckPublishedEventName
}

func (*NPCDeckPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCDeckPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type NPCDeckRetiredEvent struct {
	domain.EventMeta
	NPCDeckID           ID
	RetiredByOperatorID operator.ID
}

var npcDeckRetiredEventName = domain.NewEventName("NPCDeckRetiredEvent")

func (*NPCDeckRetiredEvent) isNPCDeckEvent() {}

func (e *NPCDeckRetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCDeckLifecycleTag(e.NPCDeckID)}
}

func (*NPCDeckRetiredEvent) EventType() domain.EventName {
	return npcDeckRetiredEventName
}

func (*NPCDeckRetiredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCDeckRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、性能・ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type NPCDeckDeletedEvent struct {
	domain.EventMeta
	NPCDeckID           ID
	Name                Name
	DeletedByOperatorID operator.ID
}

var npcDeckDeletedEventName = domain.NewEventName("NPCDeckDeletedEvent")

func (*NPCDeckDeletedEvent) isNPCDeckEvent() {}

func (e *NPCDeckDeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		NPCDeckSpecTag(e.NPCDeckID), NPCDeckLifecycleTag(e.NPCDeckID), NPCDeckNameTag(e.Name), NPCDeckNameOwnerTag(e.NPCDeckID),
	}
}

func (*NPCDeckDeletedEvent) EventType() domain.EventName {
	return npcDeckDeletedEventName
}

func (*NPCDeckDeletedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCDeckDeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
