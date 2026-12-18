package npcavatar

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// NPC のアバターのイベントは、変える面のタグを付ける（登録は使うデッキ・使う思考パターン・ライフサイクルの状態、割り当ては
// それぞれの一覧、公開・使用不可はライフサイクルの状態、削除はそれらと名簿のタグ）。名前は名簿の事実（NPCAvatarNameRegisteredEvent）なので持たない。
// 割り当てたデッキ・思考パターンのタグは付けない（相手の削除と衝突させる関係のタグは作らない。相手は公開中なら消せないため。core#226 の決定 G）
type NPCAvatarEvent interface {
	domain.Event
	isNPCAvatarEvent()
}

// 使うデッキ・思考パターンは空で始まる（既定の値が空なので、明示して持つ値が無い）
type NPCAvatarRegisteredEvent struct {
	domain.EventMeta
	NPCAvatarID            ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

var npcAvatarRegisteredEventName = domain.NewEventName("NPCAvatarRegisteredEvent")

func (*NPCAvatarRegisteredEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarDecksSpecTag(e.NPCAvatarID), NPCAvatarMindsetsSpecTag(e.NPCAvatarID), NPCAvatarLifecycleTag(e.NPCAvatarID)}
}

func (*NPCAvatarRegisteredEvent) EventType() domain.EventName {
	return npcAvatarRegisteredEventName
}

func (*NPCAvatarRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外したデッキ（今の一覧にあったもの）。割り当てと外すことをイベントに分けるのは、起きたことをそのまま残し、
// 前後の一覧を見比べずに読めるようにするため（コマンド・イベントの名前の決まり。core#87）
type NPCAvatarDecksUnassignedEvent struct {
	domain.EventMeta
	NPCAvatarID            ID
	NPCDeckIDs             []npcdeck.ID
	UnassignedByOperatorID operator.ID
}

var npcAvatarDecksUnassignedEventName = domain.NewEventName("NPCAvatarDecksUnassignedEvent")

func (*NPCAvatarDecksUnassignedEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarDecksUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarDecksSpecTag(e.NPCAvatarID)}
}

func (*NPCAvatarDecksUnassignedEvent) EventType() domain.EventName {
	return npcAvatarDecksUnassignedEventName
}

func (*NPCAvatarDecksUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarDecksUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarDecksUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てたデッキ（今の一覧に無かったもの）。一覧の後ろに足す（一覧の順は割り当てた順）
type NPCAvatarDecksAssignedEvent struct {
	domain.EventMeta
	NPCAvatarID          ID
	NPCDeckIDs           []npcdeck.ID
	AssignedByOperatorID operator.ID
}

var npcAvatarDecksAssignedEventName = domain.NewEventName("NPCAvatarDecksAssignedEvent")

func (*NPCAvatarDecksAssignedEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarDecksAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarDecksSpecTag(e.NPCAvatarID)}
}

func (*NPCAvatarDecksAssignedEvent) EventType() domain.EventName {
	return npcAvatarDecksAssignedEventName
}

func (*NPCAvatarDecksAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarDecksAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarDecksAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した思考パターン。持ち方は NPCAvatarDecksUnassignedEvent と同じ
type NPCAvatarMindsetsUnassignedEvent struct {
	domain.EventMeta
	NPCAvatarID            ID
	NPCMindsetIDs          []npcmindset.ID
	UnassignedByOperatorID operator.ID
}

var npcAvatarMindsetsUnassignedEventName = domain.NewEventName("NPCAvatarMindsetsUnassignedEvent")

func (*NPCAvatarMindsetsUnassignedEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarMindsetsUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarMindsetsSpecTag(e.NPCAvatarID)}
}

func (*NPCAvatarMindsetsUnassignedEvent) EventType() domain.EventName {
	return npcAvatarMindsetsUnassignedEventName
}

func (*NPCAvatarMindsetsUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarMindsetsUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarMindsetsUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた思考パターン。持ち方は NPCAvatarDecksAssignedEvent と同じ
type NPCAvatarMindsetsAssignedEvent struct {
	domain.EventMeta
	NPCAvatarID          ID
	NPCMindsetIDs        []npcmindset.ID
	AssignedByOperatorID operator.ID
}

var npcAvatarMindsetsAssignedEventName = domain.NewEventName("NPCAvatarMindsetsAssignedEvent")

func (*NPCAvatarMindsetsAssignedEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarMindsetsAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarMindsetsSpecTag(e.NPCAvatarID)}
}

func (*NPCAvatarMindsetsAssignedEvent) EventType() domain.EventName {
	return npcAvatarMindsetsAssignedEventName
}

func (*NPCAvatarMindsetsAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarMindsetsAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarMindsetsAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type NPCAvatarPublishedEvent struct {
	domain.EventMeta
	NPCAvatarID           ID
	PublishedByOperatorID operator.ID
}

var npcAvatarPublishedEventName = domain.NewEventName("NPCAvatarPublishedEvent")

func (*NPCAvatarPublishedEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarPublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarLifecycleTag(e.NPCAvatarID)}
}

func (*NPCAvatarPublishedEvent) EventType() domain.EventName {
	return npcAvatarPublishedEventName
}

func (*NPCAvatarPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type NPCAvatarRetiredEvent struct {
	domain.EventMeta
	NPCAvatarID         ID
	RetiredByOperatorID operator.ID
}

var npcAvatarRetiredEventName = domain.NewEventName("NPCAvatarRetiredEvent")

func (*NPCAvatarRetiredEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarRetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarLifecycleTag(e.NPCAvatarID)}
}

func (*NPCAvatarRetiredEvent) EventType() domain.EventName {
	return npcAvatarRetiredEventName
}

func (*NPCAvatarRetiredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、性能・ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 名前を持つ理由は npcmindset.NPCMindsetDeletedEvent と同じ
type NPCAvatarDeletedEvent struct {
	domain.EventMeta
	NPCAvatarID         ID
	Name                Name
	DeletedByOperatorID operator.ID
}

var npcAvatarDeletedEventName = domain.NewEventName("NPCAvatarDeletedEvent")

func (*NPCAvatarDeletedEvent) isNPCAvatarEvent() {}

func (e *NPCAvatarDeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		NPCAvatarDecksSpecTag(e.NPCAvatarID), NPCAvatarMindsetsSpecTag(e.NPCAvatarID), NPCAvatarLifecycleTag(e.NPCAvatarID),
		NPCAvatarNameTag(e.Name), NPCAvatarNameOwnerTag(e.NPCAvatarID),
	}
}

func (*NPCAvatarDeletedEvent) EventType() domain.EventName {
	return npcAvatarDeletedEventName
}

func (*NPCAvatarDeletedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarDeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
