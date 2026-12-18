package npcmindset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 思考パターンのイベントは、変える面のタグを付ける（登録は行動の種類ごとの重み・採点基準ごとの重み・ライフサイクルの状態、重みの変更は
// それぞれの重み、公開・使用不可はライフサイクルの状態、削除はそれらと名簿のタグ）。名前は名簿の事実（NPCMindsetNameRegisteredEvent）なので持たない
type NPCMindsetEvent interface {
	domain.Event
	isNPCMindsetEvent()
}

// 登録したときの重み（既定の値）を明示して持つ。既定の値を後で変えても、過去の登録のイベントから作る状態が変わらないようにするため
// （ボードの既定のルール・カードの性能の登録のイベントと同じ）
type NPCMindsetRegisteredEvent struct {
	domain.EventMeta
	NPCMindsetID           ID
	PublicID               uuid.UUID
	ActionWeights          ActionWeights
	CriterionWeights       CriterionWeights
	RegisteredByOperatorID operator.ID
}

var npcMindsetRegisteredEventName = domain.NewEventName("NPCMindsetRegisteredEvent")

func (*NPCMindsetRegisteredEvent) isNPCMindsetEvent() {}

func (e *NPCMindsetRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		NPCMindsetActionWeightsSpecTag(e.NPCMindsetID), NPCMindsetCriterionWeightsSpecTag(e.NPCMindsetID), NPCMindsetLifecycleTag(e.NPCMindsetID),
	}
}

func (*NPCMindsetRegisteredEvent) EventType() domain.EventName {
	return npcMindsetRegisteredEventName
}

func (*NPCMindsetRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の重みのすべて（差分にしない。重みは 19 個・3 個と少なく、変えた後の値がそのまま読めるため）
type NPCMindsetActionWeightsChangedEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	ActionWeights       ActionWeights
	ChangedByOperatorID operator.ID
}

var npcMindsetActionWeightsChangedEventName = domain.NewEventName("NPCMindsetActionWeightsChangedEvent")

func (*NPCMindsetActionWeightsChangedEvent) isNPCMindsetEvent() {}

func (e *NPCMindsetActionWeightsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCMindsetActionWeightsSpecTag(e.NPCMindsetID)}
}

func (*NPCMindsetActionWeightsChangedEvent) EventType() domain.EventName {
	return npcMindsetActionWeightsChangedEventName
}

func (*NPCMindsetActionWeightsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetActionWeightsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetActionWeightsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 持ち方は NPCMindsetActionWeightsChangedEvent と同じ
type NPCMindsetCriterionWeightsChangedEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	CriterionWeights    CriterionWeights
	ChangedByOperatorID operator.ID
}

var npcMindsetCriterionWeightsChangedEventName = domain.NewEventName("NPCMindsetCriterionWeightsChangedEvent")

func (*NPCMindsetCriterionWeightsChangedEvent) isNPCMindsetEvent() {}

func (e *NPCMindsetCriterionWeightsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCMindsetCriterionWeightsSpecTag(e.NPCMindsetID)}
}

func (*NPCMindsetCriterionWeightsChangedEvent) EventType() domain.EventName {
	return npcMindsetCriterionWeightsChangedEventName
}

func (*NPCMindsetCriterionWeightsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetCriterionWeightsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetCriterionWeightsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type NPCMindsetPublishedEvent struct {
	domain.EventMeta
	NPCMindsetID          ID
	PublishedByOperatorID operator.ID
}

var npcMindsetPublishedEventName = domain.NewEventName("NPCMindsetPublishedEvent")

func (*NPCMindsetPublishedEvent) isNPCMindsetEvent() {}

func (e *NPCMindsetPublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCMindsetLifecycleTag(e.NPCMindsetID)}
}

func (*NPCMindsetPublishedEvent) EventType() domain.EventName {
	return npcMindsetPublishedEventName
}

func (*NPCMindsetPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type NPCMindsetRetiredEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	RetiredByOperatorID operator.ID
}

var npcMindsetRetiredEventName = domain.NewEventName("NPCMindsetRetiredEvent")

func (*NPCMindsetRetiredEvent) isNPCMindsetEvent() {}

func (e *NPCMindsetRetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCMindsetLifecycleTag(e.NPCMindsetID)}
}

func (*NPCMindsetRetiredEvent) EventType() domain.EventName {
	return npcMindsetRetiredEventName
}

func (*NPCMindsetRetiredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、性能・ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type NPCMindsetDeletedEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	Name                Name
	DeletedByOperatorID operator.ID
}

var npcMindsetDeletedEventName = domain.NewEventName("NPCMindsetDeletedEvent")

func (*NPCMindsetDeletedEvent) isNPCMindsetEvent() {}

func (e *NPCMindsetDeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		NPCMindsetActionWeightsSpecTag(e.NPCMindsetID), NPCMindsetCriterionWeightsSpecTag(e.NPCMindsetID), NPCMindsetLifecycleTag(e.NPCMindsetID),
		NPCMindsetNameTag(e.Name), NPCMindsetNameOwnerTag(e.NPCMindsetID),
	}
}

func (*NPCMindsetDeletedEvent) EventType() domain.EventName {
	return npcMindsetDeletedEventName
}

func (*NPCMindsetDeletedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetDeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
