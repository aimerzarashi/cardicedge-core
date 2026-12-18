package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前の名簿に、この名前をこの NPC のアバターが使うと載せた事実
type NPCAvatarNameRegisteredEvent struct {
	domain.EventMeta
	Name        Name
	NPCAvatarID ID
}

var npcAvatarNameRegisteredEventName = domain.NewEventName("NPCAvatarNameRegisteredEvent")

func (*NPCAvatarNameRegisteredEvent) isNPCAvatarEvent() {}

// NPC のアバターのタグを付けないのは、名簿の操作と割り当て・状態の操作を衝突させないため
func (e *NPCAvatarNameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NPCAvatarNameTag(e.Name), NPCAvatarNameOwnerTag(e.NPCAvatarID)}
}

func (*NPCAvatarNameRegisteredEvent) EventType() domain.EventName {
	return npcAvatarNameRegisteredEventName
}

func (*NPCAvatarNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、この NPC のアバターの名前を変えた事実。前の名前を持つ理由は card.NameChangedEvent と同じ
type NPCAvatarNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	NPCAvatarID         ID
	ChangedByOperatorID operator.ID
}

var npcAvatarNameChangedEventName = domain.NewEventName("NPCAvatarNameChangedEvent")

func (*NPCAvatarNameChangedEvent) isNPCAvatarEvent() {}

// 比べ方をそろえると同じ名前への変更は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NPCAvatarNameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NPCAvatarNameTag(e.PreviousName), NPCAvatarNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NPCAvatarNameOwnerTag(e.NPCAvatarID)}
	}
	return []domain.Tag{previous, next, NPCAvatarNameOwnerTag(e.NPCAvatarID)}
}

func (*NPCAvatarNameChangedEvent) EventType() domain.EventName {
	return npcAvatarNameChangedEventName
}

func (*NPCAvatarNameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NPCAvatarNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
