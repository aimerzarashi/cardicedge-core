package npcdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前の名簿に、この名前をこのNPC のデッキが使うと載せた事実
type NPCDeckNameRegisteredEvent struct {
	domain.EventMeta
	Name      Name
	NPCDeckID ID
}

var npcDeckNameRegisteredEventName = domain.NewEventName("NPCDeckNameRegisteredEvent")

func (*NPCDeckNameRegisteredEvent) isNPCDeckEvent() {}

// NPC のデッキのタグを付けないのは、名簿の操作と枚数・状態の操作を衝突させないため
func (e *NPCDeckNameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCDeckNameTag(e.Name), NPCDeckNameOwnerTag(e.NPCDeckID)}
}

func (*NPCDeckNameRegisteredEvent) EventType() domain.EventName {
	return npcDeckNameRegisteredEventName
}

func (*NPCDeckNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCDeckNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このNPC のデッキの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NPCDeckNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	NPCDeckID           ID
	ChangedByOperatorID operator.ID
}

var npcDeckNameChangedEventName = domain.NewEventName("NPCDeckNameChangedEvent")

func (*NPCDeckNameChangedEvent) isNPCDeckEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NPCDeckNameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NPCDeckNameTag(e.PreviousName), NPCDeckNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NPCDeckNameOwnerTag(e.NPCDeckID)}
	}
	return []domain.Tag{previous, next, NPCDeckNameOwnerTag(e.NPCDeckID)}
}

func (*NPCDeckNameChangedEvent) EventType() domain.EventName {
	return npcDeckNameChangedEventName
}

func (*NPCDeckNameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCDeckNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
