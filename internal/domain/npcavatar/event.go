package npcavatar

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName          = domain.NewEventName("NPCAvatarRegisteredEvent")
	decksUnassignedEventName     = domain.NewEventName("NPCAvatarDecksUnassignedEvent")
	decksAssignedEventName       = domain.NewEventName("NPCAvatarDecksAssignedEvent")
	mindsetsUnassignedEventName  = domain.NewEventName("NPCAvatarMindsetsUnassignedEvent")
	mindsetsAssignedEventName    = domain.NewEventName("NPCAvatarMindsetsAssignedEvent")
	publishedEventName           = domain.NewEventName("NPCAvatarPublishedEvent")
	availabilityChangedEventName = domain.NewEventName("NPCAvatarAvailabilityChangedEvent")
	deletedEventName             = domain.NewEventName("NPCAvatarDeletedEvent")
	nameChangedEventName         = domain.NewEventName("NPCAvatarNameChangedEvent")
)

// NPC のアバターのイベントは、変える面のタグを付ける（登録はすべての面と名簿のタグ、割り当てはそれぞれの一覧、
// 使用可否の変更は使用可否、公開は公開のタグ、削除はライフサイクルの状態と名簿のタグ、名前の変更は名簿のタグ）。
// 割り当てたデッキ・思考パターンのタグは付けない（相手の削除と衝突させる関係のタグは作らない。割り当てた相手が消えていれば、公開のときに断るため。core#226 の決定 G）
type Event interface {
	domain.Event
	isNPCAvatarEvent()
}

// 使うデッキ・思考パターンは空で始まる（既定の値が空なので、明示して持つ値が無い）。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230）
type RegisteredEvent struct {
	domain.EventMeta
	NPCAvatarID            ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isNPCAvatarEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		DecksSpecTag(e.NPCAvatarID),
		MindsetsSpecTag(e.NPCAvatarID),
		LifecycleTag(e.NPCAvatarID),
		AvailabilityTag(e.NPCAvatarID),
		NameTag(e.Name),
		NameOwnerTag(e.NPCAvatarID),
	}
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

// 公開した時点の姿をまるごと持つ（Snapshot）。公開するたびに出し、game に渡すものはこのイベントだけから作る（core#231）。
// 参照先は ID だけを持ち、参照先の中身は参照先の公開のイベントから読む
type PublishedEvent struct {
	domain.EventMeta
	NPCAvatarID           ID
	Name                  Name
	Availability          master.Availability
	NPCDeckIDs            []npcdeck.ID
	NPCMindsetIDs         []npcmindset.ID
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isNPCAvatarEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.NPCAvatarID)}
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

// 変えた後の使用可否を持つ。使用不可と使用可でイベントを分けないのは、持つ項目が同じで、値を変えるほかのイベントとそろうため（core#231）
type AvailabilityChangedEvent struct {
	domain.EventMeta
	NPCAvatarID         ID
	Availability        master.Availability
	ChangedByOperatorID operator.ID
}

func (*AvailabilityChangedEvent) isNPCAvatarEvent() {}

func (e *AvailabilityChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{AvailabilityTag(e.NPCAvatarID)}
}

func (*AvailabilityChangedEvent) EventType() domain.EventName {
	return availabilityChangedEventName
}

func (*AvailabilityChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCAvatarAvailabilityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &AvailabilityChangedEvent{EventMeta: meta}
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
