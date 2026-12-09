package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前の名簿に、この名前をこのカードが使うと載せた事実。種類（クリーチャー・アイテム・スペル）によらない 1 つの名簿
type CardNameRegisteredEvent struct {
	domain.EventMeta
	Name   Name
	CardID ID
}

var cardNameRegisteredEventName = domain.NewEventName("CardNameRegisteredEvent")

func (*CardNameRegisteredEvent) isCardEvent() {}

// カードのタグを付けないのは、カードの判断が名前を使わず、名簿の操作とカードの操作を衝突させないため
func (e *CardNameRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{CardNameTag(e.Name)}
}

func (*CardNameRegisteredEvent) EventType() domain.EventName {
	return cardNameRegisteredEventName
}

func (*CardNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeCardNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
