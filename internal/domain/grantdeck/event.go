package grantdeck

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName        = domain.NewEventName("GrantDeckRegisteredEvent")
	cardCountsChangedEventName = domain.NewEventName("GrantDeckCardCountsChangedEvent")
	publishedEventName         = domain.NewEventName("GrantDeckPublishedEvent")
	retiredEventName           = domain.NewEventName("GrantDeckRetiredEvent")
	deletedEventName           = domain.NewEventName("GrantDeckDeletedEvent")
	nameRegisteredEventName    = domain.NewEventName("GrantDeckNameRegisteredEvent")
	nameChangedEventName       = domain.NewEventName("GrantDeckNameChangedEvent")
)

// 配布デッキのイベントは、変える面のタグを付ける（登録は性能とライフサイクルの状態、枚数の変更は性能、公開・使用不可はライフサイクルの状態、
// 削除はライフサイクルの状態と名簿のタグ）。名前は名簿の事実（NameRegisteredEvent）なので持たない
type Event interface {
	domain.Event
	isGrantDeckEvent()
}

// 空のデッキを作る（プリセットデッキから写して作る形は、プリセットデッキと一緒に無くした。core#223）
type RegisteredEvent struct {
	domain.EventMeta
	GrantDeckID            ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isGrantDeckEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.GrantDeckID), LifecycleTag(e.GrantDeckID)}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変わった分だけを、カードの ID の順に持つ
type CardCountsChangedEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	Changes             []CardCountChange
	ChangedByOperatorID operator.ID
}

func (*CardCountsChangedEvent) isGrantDeckEvent() {}

func (e *CardCountsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.GrantDeckID)}
}

func (*CardCountsChangedEvent) EventType() domain.EventName {
	return cardCountsChangedEventName
}

func (*CardCountsChangedEvent) SchemaVersion() int {
	return 1
}

// Delta はイベントの中だけの値でほかの関数に渡さないので、型にしない
type CardCountChange struct {
	CardID card.ID
	Delta  int
}

func decodeGrantDeckCardCountsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCountsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type PublishedEvent struct {
	domain.EventMeta
	GrantDeckID           ID
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isGrantDeckEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.GrantDeckID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type RetiredEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	RetiredByOperatorID operator.ID
}

func (*RetiredEvent) isGrantDeckEvent() {}

func (e *RetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.GrantDeckID)}
}

func (*RetiredEvent) EventType() domain.EventName {
	return retiredEventName
}

func (*RetiredEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 性能のタグを付けないのは、削除の後に性能は読まれず（有るかはライフサイクルで見る）、書く理由が無いため。
// 削除は性能のタグを書かないが、画面が見た後に中身が変わっていれば断るために、読んで比べる。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type DeletedEvent struct {
	domain.EventMeta
	GrantDeckID         ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*DeletedEvent) isGrantDeckEvent() {}

func (e *DeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.GrantDeckID),
		NameTag(e.Name),
		NameOwnerTag(e.GrantDeckID),
	}
}

func (*DeletedEvent) EventType() domain.EventName {
	return deletedEventName
}

func (*DeletedEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこの配布デッキが使うと載せた事実
type NameRegisteredEvent struct {
	domain.EventMeta
	Name        Name
	GrantDeckID ID
}

func (*NameRegisteredEvent) isGrantDeckEvent() {}

// 配布デッキのタグを付けないのは、名簿の操作と枚数・状態の操作を衝突させないため
func (e *NameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NameTag(e.Name), NameOwnerTag(e.GrantDeckID)}
}

func (*NameRegisteredEvent) EventType() domain.EventName {
	return nameRegisteredEventName
}

func (*NameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、この配布デッキの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	GrantDeckID         ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isGrantDeckEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.GrantDeckID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.GrantDeckID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeGrantDeckNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
