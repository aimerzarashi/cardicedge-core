package presetdeck

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName          = domain.NewEventName("PresetDeckRegisteredEvent")
	cardCountsChangedEventName   = domain.NewEventName("PresetDeckCardCountsChangedEvent")
	publishedEventName           = domain.NewEventName("PresetDeckPublishedEvent")
	availabilityChangedEventName = domain.NewEventName("PresetDeckAvailabilityChangedEvent")
	deletedEventName             = domain.NewEventName("PresetDeckDeletedEvent")
	nameChangedEventName         = domain.NewEventName("PresetDeckNameChangedEvent")
)

// プリセットデッキのイベントは、変える面のタグを付ける（登録はすべての面と名簿のタグ、枚数の変更は性能、使用可否の変更は使用可否、公開は公開のタグ、
// 削除はライフサイクルの状態と名簿のタグ、名前の変更は名簿のタグ）
type Event interface {
	domain.Event
	isPresetDeckEvent()
}

// 名前を付けて空のデッキを作る（プリセットデッキから写して作る形は、プリセットデッキと一緒に無くした。core#223）。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230）
type RegisteredEvent struct {
	domain.EventMeta
	PresetDeckID           ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isPresetDeckEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		SpecTag(e.PresetDeckID),
		LifecycleTag(e.PresetDeckID),
		AvailabilityTag(e.PresetDeckID),
		NameTag(e.Name),
		NameOwnerTag(e.PresetDeckID),
	}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

func decodePresetDeckRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変わった分だけを、カードの ID の順に持つ
type CardCountsChangedEvent struct {
	domain.EventMeta
	PresetDeckID        ID
	Changes             []CardCountChange
	ChangedByOperatorID operator.ID
}

func (*CardCountsChangedEvent) isPresetDeckEvent() {}

func (e *CardCountsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.PresetDeckID)}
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

func decodePresetDeckCardCountsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCountsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開した時点の姿をまるごと持つ（Snapshot）。公開するたびに出し、game に渡すものはこのイベントだけから作る（core#231）。
// 参照先は ID だけを持ち、参照先の中身は参照先の公開のイベントから読む
type PublishedEvent struct {
	domain.EventMeta
	PresetDeckID          ID
	Name                  Name
	Availability          master.Availability
	Cards                 []DeckCard
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isPresetDeckEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.PresetDeckID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodePresetDeckPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type DeckCard struct {
	CardID   card.ID
	Quantity card.DeckQuantity
}

// 変えた後の使用可否を持つ。使用不可と使用可でイベントを分けないのは、持つ項目が同じで、値を変えるほかのイベントとそろうため（core#231）
type AvailabilityChangedEvent struct {
	domain.EventMeta
	PresetDeckID        ID
	Availability        master.Availability
	ChangedByOperatorID operator.ID
}

func (*AvailabilityChangedEvent) isPresetDeckEvent() {}

func (e *AvailabilityChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{AvailabilityTag(e.PresetDeckID)}
}

func (*AvailabilityChangedEvent) EventType() domain.EventName {
	return availabilityChangedEventName
}

func (*AvailabilityChangedEvent) SchemaVersion() int {
	return 1
}

func decodePresetDeckAvailabilityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &AvailabilityChangedEvent{EventMeta: meta}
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
	PresetDeckID        ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*DeletedEvent) isPresetDeckEvent() {}

func (e *DeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.PresetDeckID),
		NameTag(e.Name),
		NameOwnerTag(e.PresetDeckID),
	}
}

func (*DeletedEvent) EventType() domain.EventName {
	return deletedEventName
}

func (*DeletedEvent) SchemaVersion() int {
	return 1
}

func decodePresetDeckDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このプリセットデッキの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	PresetDeckID        ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isPresetDeckEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.PresetDeckID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.PresetDeckID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodePresetDeckNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
