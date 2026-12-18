package npcdeck

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName        = domain.NewEventName("NPCDeckRegisteredEvent")
	cardCountsChangedEventName = domain.NewEventName("NPCDeckCardCountsChangedEvent")
	publishedEventName         = domain.NewEventName("NPCDeckPublishedEvent")
	retiredEventName           = domain.NewEventName("NPCDeckRetiredEvent")
	deletedEventName           = domain.NewEventName("NPCDeckDeletedEvent")
	nameRegisteredEventName    = domain.NewEventName("NPCDeckNameRegisteredEvent")
	nameChangedEventName       = domain.NewEventName("NPCDeckNameChangedEvent")
)

// NPC のデッキのイベントは、変える面のタグを付ける（登録は性能とライフサイクルの状態、枚数の変更は性能、公開・使用不可はライフサイクルの状態、
// 削除はライフサイクルの状態と名簿のタグ）。名前は名簿の事実（NameRegisteredEvent）なので持たない
type Event interface {
	domain.Event
	isNPCDeckEvent()
}

// 空のデッキを作る（プリセットデッキから写して作る形は、プリセットデッキと一緒に無くした。core#223）
type RegisteredEvent struct {
	domain.EventMeta
	NPCDeckID              ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isNPCDeckEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.NPCDeckID), LifecycleTag(e.NPCDeckID)}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変わった分だけを、カードの ID の順に持つ
type CardCountsChangedEvent struct {
	domain.EventMeta
	NPCDeckID           ID
	Changes             []CardCountChange
	ChangedByOperatorID operator.ID
}

func (*CardCountsChangedEvent) isNPCDeckEvent() {}

func (e *CardCountsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.NPCDeckID)}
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

func decodeNPCDeckCardCountsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCountsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type PublishedEvent struct {
	domain.EventMeta
	NPCDeckID             ID
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isNPCDeckEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.NPCDeckID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type RetiredEvent struct {
	domain.EventMeta
	NPCDeckID           ID
	RetiredByOperatorID operator.ID
}

func (*RetiredEvent) isNPCDeckEvent() {}

func (e *RetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.NPCDeckID)}
}

func (*RetiredEvent) EventType() domain.EventName {
	return retiredEventName
}

func (*RetiredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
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
	NPCDeckID           ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*DeletedEvent) isNPCDeckEvent() {}

func (e *DeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.NPCDeckID),
		NameTag(e.Name),
		NameOwnerTag(e.NPCDeckID),
	}
}

func (*DeletedEvent) EventType() domain.EventName {
	return deletedEventName
}

func (*DeletedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこの NPC のデッキが使うと載せた事実
type NameRegisteredEvent struct {
	domain.EventMeta
	Name      Name
	NPCDeckID ID
}

func (*NameRegisteredEvent) isNPCDeckEvent() {}

// NPC のデッキのタグを付けないのは、名簿の操作と枚数・状態の操作を衝突させないため
func (e *NameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NameTag(e.Name), NameOwnerTag(e.NPCDeckID)}
}

func (*NameRegisteredEvent) EventType() domain.EventName {
	return nameRegisteredEventName
}

func (*NameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、この NPC のデッキの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	NPCDeckID           ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isNPCDeckEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.NPCDeckID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.NPCDeckID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCDeckNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
