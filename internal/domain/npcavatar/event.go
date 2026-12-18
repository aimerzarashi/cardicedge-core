package npcavatar

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName         = domain.NewEventName("NPCAvatarRegisteredEvent")
	decksUnassignedEventName    = domain.NewEventName("NPCAvatarDecksUnassignedEvent")
	decksAssignedEventName      = domain.NewEventName("NPCAvatarDecksAssignedEvent")
	mindsetsUnassignedEventName = domain.NewEventName("NPCAvatarMindsetsUnassignedEvent")
	mindsetsAssignedEventName   = domain.NewEventName("NPCAvatarMindsetsAssignedEvent")
	publishedEventName          = domain.NewEventName("NPCAvatarPublishedEvent")
	retiredEventName            = domain.NewEventName("NPCAvatarRetiredEvent")
	deletedEventName            = domain.NewEventName("NPCAvatarDeletedEvent")
	nameRegisteredEventName     = domain.NewEventName("NPCAvatarNameRegisteredEvent")
	nameChangedEventName        = domain.NewEventName("NPCAvatarNameChangedEvent")
)

// NPC のアバターのイベントは、変える面のタグを付ける（登録は使うデッキ・使う思考パターン・ライフサイクルの状態、割り当ては
// それぞれの一覧、公開・使用不可はライフサイクルの状態、削除はライフサイクルの状態と名簿のタグ）。名前は名簿の事実（NameRegisteredEvent）なので持たない。
// 割り当てたデッキ・思考パターンのタグは付けない（相手の削除と衝突させる関係のタグは作らない。相手は公開中なら消せないため。core#226 の決定 G）
type Event interface {
	domain.Event
	isNPCAvatarEvent()
}

// 使うデッキ・思考パターンは空で始まる（既定の値が空なので、明示して持つ値が無い）
type RegisteredEvent struct {
	domain.EventMeta
	NPCAvatarID            ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isNPCAvatarEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{DecksSpecTag(e.NPCAvatarID), MindsetsSpecTag(e.NPCAvatarID), LifecycleTag(e.NPCAvatarID)}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外したデッキ（今の一覧にあったもの）。割り当てと外すことをイベントに分けるのは、起きたことをそのまま残し、
// 前後の一覧を見比べずに読めるようにするため（コマンド・イベントの名前の決まり。core#87）
type DecksUnassignedEvent struct {
	domain.EventMeta
	NPCAvatarID            ID
	NPCDeckIDs             []npcdeck.ID
	UnassignedByOperatorID operator.ID
}

func (*DecksUnassignedEvent) isNPCAvatarEvent() {}

func (e *DecksUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{DecksSpecTag(e.NPCAvatarID)}
}

func (*DecksUnassignedEvent) EventType() domain.EventName {
	return decksUnassignedEventName
}

func (*DecksUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarDecksUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DecksUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てたデッキ（今の一覧に無かったもの）。一覧の後ろに足す（一覧の順は割り当てた順）
type DecksAssignedEvent struct {
	domain.EventMeta
	NPCAvatarID          ID
	NPCDeckIDs           []npcdeck.ID
	AssignedByOperatorID operator.ID
}

func (*DecksAssignedEvent) isNPCAvatarEvent() {}

func (e *DecksAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{DecksSpecTag(e.NPCAvatarID)}
}

func (*DecksAssignedEvent) EventType() domain.EventName {
	return decksAssignedEventName
}

func (*DecksAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarDecksAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DecksAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した思考パターン。持ち方は DecksUnassignedEvent と同じ
type MindsetsUnassignedEvent struct {
	domain.EventMeta
	NPCAvatarID            ID
	NPCMindsetIDs          []npcmindset.ID
	UnassignedByOperatorID operator.ID
}

func (*MindsetsUnassignedEvent) isNPCAvatarEvent() {}

func (e *MindsetsUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{MindsetsSpecTag(e.NPCAvatarID)}
}

func (*MindsetsUnassignedEvent) EventType() domain.EventName {
	return mindsetsUnassignedEventName
}

func (*MindsetsUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarMindsetsUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &MindsetsUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた思考パターン。持ち方は DecksAssignedEvent と同じ
type MindsetsAssignedEvent struct {
	domain.EventMeta
	NPCAvatarID          ID
	NPCMindsetIDs        []npcmindset.ID
	AssignedByOperatorID operator.ID
}

func (*MindsetsAssignedEvent) isNPCAvatarEvent() {}

func (e *MindsetsAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{MindsetsSpecTag(e.NPCAvatarID)}
}

func (*MindsetsAssignedEvent) EventType() domain.EventName {
	return mindsetsAssignedEventName
}

func (*MindsetsAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarMindsetsAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &MindsetsAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type PublishedEvent struct {
	domain.EventMeta
	NPCAvatarID           ID
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isNPCAvatarEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.NPCAvatarID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type RetiredEvent struct {
	domain.EventMeta
	NPCAvatarID         ID
	RetiredByOperatorID operator.ID
}

func (*RetiredEvent) isNPCAvatarEvent() {}

func (e *RetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.NPCAvatarID)}
}

func (*RetiredEvent) EventType() domain.EventName {
	return retiredEventName
}

func (*RetiredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 使うデッキ・使う思考パターンのタグを付けないのは、削除の後にそれらは読まれず（有るかはライフサイクルで見る）、書く理由が無いため。
// 削除はそれらのタグを書かないが、画面が見た後に中身が変わっていれば断るために、読んで比べる。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type DeletedEvent struct {
	domain.EventMeta
	NPCAvatarID         ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*DeletedEvent) isNPCAvatarEvent() {}

func (e *DeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.NPCAvatarID),
		NameTag(e.Name),
		NameOwnerTag(e.NPCAvatarID),
	}
}

func (*DeletedEvent) EventType() domain.EventName {
	return deletedEventName
}

func (*DeletedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこの NPC のアバターが使うと載せた事実
type NameRegisteredEvent struct {
	domain.EventMeta
	Name        Name
	NPCAvatarID ID
}

func (*NameRegisteredEvent) isNPCAvatarEvent() {}

// NPC のアバターのタグを付けないのは、名簿の操作と割り当て・状態の操作を衝突させないため
func (e *NameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NameTag(e.Name), NameOwnerTag(e.NPCAvatarID)}
}

func (*NameRegisteredEvent) EventType() domain.EventName {
	return nameRegisteredEventName
}

func (*NameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、この NPC のアバターの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	NPCAvatarID         ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isNPCAvatarEvent() {}

// 比べ方をそろえると同じ名前への変更は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.NPCAvatarID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.NPCAvatarID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
