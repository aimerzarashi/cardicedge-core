package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前の名簿に、この名前をこのボードが使うと載せた事実
type BoardNameRegisteredEvent struct {
	domain.EventMeta
	Name    Name
	BoardID ID
}

var boardNameRegisteredEventName = domain.NewEventName("BoardNameRegisteredEvent")

func (*BoardNameRegisteredEvent) isBoardEvent() {}

// ボードのタグを付けないのは、名簿の操作とレイアウト・状態の操作を衝突させないため
func (e *BoardNameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardNameTag(e.Name), BoardNameOwnerTag(e.BoardID)}
}

func (*BoardNameRegisteredEvent) EventType() domain.EventName {
	return boardNameRegisteredEventName
}

func (*BoardNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeBoardNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このボードの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type BoardNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	BoardID             ID
	ChangedByOperatorID operator.ID
}

var boardNameChangedEventName = domain.NewEventName("BoardNameChangedEvent")

func (*BoardNameChangedEvent) isBoardEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *BoardNameChangedEvent) WriteTags() []domain.Tag {
	previous, next := BoardNameTag(e.PreviousName), BoardNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, BoardNameOwnerTag(e.BoardID)}
	}
	return []domain.Tag{previous, next, BoardNameOwnerTag(e.BoardID)}
}

func (*BoardNameChangedEvent) EventType() domain.EventName {
	return boardNameChangedEventName
}

func (*BoardNameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
