package npcmindset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前の名簿に、この名前をこの思考パターンが使うと載せた事実
type NPCMindsetNameRegisteredEvent struct {
	domain.EventMeta
	Name         Name
	NPCMindsetID ID
}

var npcMindsetNameRegisteredEventName = domain.NewEventName("NPCMindsetNameRegisteredEvent")

func (*NPCMindsetNameRegisteredEvent) isNPCMindsetEvent() {}

// 思考パターンのタグを付けないのは、名簿の操作と重み・状態の操作を衝突させないため
func (e *NPCMindsetNameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCMindsetNameTag(e.Name), NPCMindsetNameOwnerTag(e.NPCMindsetID)}
}

func (*NPCMindsetNameRegisteredEvent) EventType() domain.EventName {
	return npcMindsetNameRegisteredEventName
}

func (*NPCMindsetNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、この思考パターンの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NPCMindsetNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	NPCMindsetID        ID
	ChangedByOperatorID operator.ID
}

var npcMindsetNameChangedEventName = domain.NewEventName("NPCMindsetNameChangedEvent")

func (*NPCMindsetNameChangedEvent) isNPCMindsetEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NPCMindsetNameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NPCMindsetNameTag(e.PreviousName), NPCMindsetNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NPCMindsetNameOwnerTag(e.NPCMindsetID)}
	}
	return []domain.Tag{previous, next, NPCMindsetNameOwnerTag(e.NPCMindsetID)}
}

func (*NPCMindsetNameChangedEvent) EventType() domain.EventName {
	return npcMindsetNameChangedEventName
}

func (*NPCMindsetNameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCMindsetNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
