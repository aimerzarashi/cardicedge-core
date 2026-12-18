package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前の名簿に、この名前をこのスターターセットが使うと載せた事実
type StarterSetNameRegisteredEvent struct {
	domain.EventMeta
	Name         Name
	StarterSetID ID
}

var starterSetNameRegisteredEventName = domain.NewEventName("StarterSetNameRegisteredEvent")

func (*StarterSetNameRegisteredEvent) isStarterSetEvent() {}

// スターターセットのタグを付けないのは、名簿の操作と割り当て・状態の操作を衝突させないため
func (e *StarterSetNameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetNameTag(e.Name), StarterSetNameOwnerTag(e.StarterSetID)}
}

func (*StarterSetNameRegisteredEvent) EventType() domain.EventName {
	return starterSetNameRegisteredEventName
}

func (*StarterSetNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このスターターセットの名前を変えた事実。前の名前を持つ理由は card.NameChangedEvent と同じ
type StarterSetNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	StarterSetID        ID
	ChangedByOperatorID operator.ID
}

var starterSetNameChangedEventName = domain.NewEventName("StarterSetNameChangedEvent")

func (*StarterSetNameChangedEvent) isStarterSetEvent() {}

// 比べ方をそろえると同じ名前への変更は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *StarterSetNameChangedEvent) WriteTags() []domain.Tag {
	previous, next := StarterSetNameTag(e.PreviousName), StarterSetNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, StarterSetNameOwnerTag(e.StarterSetID)}
	}
	return []domain.Tag{previous, next, StarterSetNameOwnerTag(e.StarterSetID)}
}

func (*StarterSetNameChangedEvent) EventType() domain.EventName {
	return starterSetNameChangedEventName
}

func (*StarterSetNameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
