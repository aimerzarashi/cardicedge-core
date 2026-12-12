package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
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
	return []domain.Tag{CardNameTag(e.Name), CardNameOwnerTag(e.CardID)}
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

// 名簿の上で、このカードの名前を変えた事実。前の名前は手放され、ほかのカードが使える。
// 前の名前を持つのは、手放したことを前の名前のタグにも残すため（後でその名前を登録する操作は、前の名前のタグだけを読む）
type CardNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	CardID              ID
	ChangedByOperatorID operator.ID
}

var cardNameChangedEventName = domain.NewEventName("CardNameChangedEvent")

func (*CardNameChangedEvent) isCardEvent() {}

// カードのタグを付けない理由は CardNameRegisteredEvent と同じ（性能の変更と衝突させない）。
// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *CardNameChangedEvent) Tags() []domain.Tag {
	previous, next := CardNameTag(e.PreviousName), CardNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, CardNameOwnerTag(e.CardID)}
	}
	return []domain.Tag{previous, next, CardNameOwnerTag(e.CardID)}
}

func (*CardNameChangedEvent) EventType() domain.EventName {
	return cardNameChangedEventName
}

func (*CardNameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
