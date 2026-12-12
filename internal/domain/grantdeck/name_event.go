package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前の名簿に、この名前をこの配布デッキが使うと載せた事実
type GrantDeckNameRegisteredEvent struct {
	domain.EventMeta
	Name        Name
	GrantDeckID ID
}

var grantDeckNameRegisteredEventName = domain.NewEventName("GrantDeckNameRegisteredEvent")

func (*GrantDeckNameRegisteredEvent) isGrantDeckEvent() {}

// 配布デッキのタグを付けないのは、名簿の操作と枚数・状態の操作を衝突させないため
func (e *GrantDeckNameRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckNameTag(e.Name), GrantDeckNameOwnerTag(e.GrantDeckID)}
}

func (*GrantDeckNameRegisteredEvent) EventType() domain.EventName {
	return grantDeckNameRegisteredEventName
}

func (*GrantDeckNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、この配布デッキの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.CardNameChangedEvent と同じ）
type GrantDeckNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	GrantDeckID         ID
	ChangedByOperatorID operator.ID
}

var grantDeckNameChangedEventName = domain.NewEventName("GrantDeckNameChangedEvent")

func (*GrantDeckNameChangedEvent) isGrantDeckEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *GrantDeckNameChangedEvent) Tags() []domain.Tag {
	previous, next := GrantDeckNameTag(e.PreviousName), GrantDeckNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, GrantDeckNameOwnerTag(e.GrantDeckID)}
	}
	return []domain.Tag{previous, next, GrantDeckNameOwnerTag(e.GrantDeckID)}
}

func (*GrantDeckNameChangedEvent) EventType() domain.EventName {
	return grantDeckNameChangedEventName
}

func (*GrantDeckNameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
