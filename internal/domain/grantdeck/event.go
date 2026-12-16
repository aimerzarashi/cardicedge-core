package grantdeck

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 配布デッキのイベントは、変える面のタグを付ける（登録は性能とライフサイクルの状態、枚数の変更は性能、公開・使用不可はライフサイクルの状態、
// 削除はそれらと名簿のタグ）。名前は名簿の事実（GrantDeckNameRegisteredEvent）なので持たない
type GrantDeckEvent interface {
	domain.Event
	isGrantDeckEvent()
}

// 空のデッキを作る（プリセットデッキから写して作る形は、プリセットデッキと一緒に無くした。core#223）
type GrantDeckRegisteredEvent struct {
	domain.EventMeta
	GrantDeckID            ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

func (*GrantDeckRegisteredEvent) isGrantDeckEvent() {}

func (e *GrantDeckRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckSpecTag(e.GrantDeckID), GrantDeckLifecycleTag(e.GrantDeckID)}
}

func (*GrantDeckRegisteredEvent) EventType() domain.EventName {
	return grantDeckRegisteredEventName
}

func (*GrantDeckRegisteredEvent) SchemaVersion() int {
	return 1
}

var grantDeckRegisteredEventName = domain.NewEventName("GrantDeckRegisteredEvent")

func decodeGrantDeckRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変わった分だけを、カードの ID の順に持つ
type GrantDeckCardCountsChangedEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	Changes             []GrantDeckCardCountChange
	ChangedByOperatorID operator.ID
}

func (*GrantDeckCardCountsChangedEvent) isGrantDeckEvent() {}

func (e *GrantDeckCardCountsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckSpecTag(e.GrantDeckID)}
}

func (*GrantDeckCardCountsChangedEvent) EventType() domain.EventName {
	return grantDeckCardCountsChangedEventName
}

func (*GrantDeckCardCountsChangedEvent) SchemaVersion() int {
	return 1
}

// Delta はイベントの中だけの値でほかの関数に渡さないので、型にしない
type GrantDeckCardCountChange struct {
	CardID card.ID
	Delta  int
}

var grantDeckCardCountsChangedEventName = domain.NewEventName("GrantDeckCardCountsChangedEvent")

func decodeGrantDeckCardCountsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckCardCountsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type GrantDeckPublishedEvent struct {
	domain.EventMeta
	GrantDeckID           ID
	PublishedByOperatorID operator.ID
}

func (*GrantDeckPublishedEvent) isGrantDeckEvent() {}

func (e *GrantDeckPublishedEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckLifecycleTag(e.GrantDeckID)}
}

func (*GrantDeckPublishedEvent) EventType() domain.EventName {
	return grantDeckPublishedEventName
}

func (*GrantDeckPublishedEvent) SchemaVersion() int {
	return 1
}

var grantDeckPublishedEventName = domain.NewEventName("GrantDeckPublishedEvent")

func decodeGrantDeckPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type GrantDeckRetiredEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	RetiredByOperatorID operator.ID
}

func (*GrantDeckRetiredEvent) isGrantDeckEvent() {}

func (e *GrantDeckRetiredEvent) Tags() []domain.Tag {
	return []domain.Tag{GrantDeckLifecycleTag(e.GrantDeckID)}
}

func (*GrantDeckRetiredEvent) EventType() domain.EventName {
	return grantDeckRetiredEventName
}

func (*GrantDeckRetiredEvent) SchemaVersion() int {
	return 1
}

var grantDeckRetiredEventName = domain.NewEventName("GrantDeckRetiredEvent")

func decodeGrantDeckRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、性能・ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type GrantDeckDeletedEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*GrantDeckDeletedEvent) isGrantDeckEvent() {}

func (e *GrantDeckDeletedEvent) Tags() []domain.Tag {
	return []domain.Tag{
		GrantDeckSpecTag(e.GrantDeckID),
		GrantDeckLifecycleTag(e.GrantDeckID),
		GrantDeckNameTag(e.Name),
		GrantDeckNameOwnerTag(e.GrantDeckID),
	}
}

func (*GrantDeckDeletedEvent) EventType() domain.EventName {
	return grantDeckDeletedEventName
}

func (*GrantDeckDeletedEvent) SchemaVersion() int {
	return 1
}

var grantDeckDeletedEventName = domain.NewEventName("GrantDeckDeletedEvent")

func decodeGrantDeckDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckDeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこの配布デッキが使うと載せた事実
type GrantDeckNameRegisteredEvent struct {
	domain.EventMeta
	Name        Name
	GrantDeckID ID
}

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

var grantDeckNameRegisteredEventName = domain.NewEventName("GrantDeckNameRegisteredEvent")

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

var grantDeckNameChangedEventName = domain.NewEventName("GrantDeckNameChangedEvent")

func decodeGrantDeckNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDeckNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
