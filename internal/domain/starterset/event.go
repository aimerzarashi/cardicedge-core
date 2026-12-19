package starterset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

var (
	registeredEventName                  = domain.NewEventName("StarterSetRegisteredEvent")
	unlockPresetDecksUnassignedEventName = domain.NewEventName("StarterSetUnlockPresetDecksUnassignedEvent")
	unlockPresetDecksAssignedEventName   = domain.NewEventName("StarterSetUnlockPresetDecksAssignedEvent")
	unlockBoardsUnassignedEventName      = domain.NewEventName("StarterSetUnlockBoardsUnassignedEvent")
	unlockBoardsAssignedEventName        = domain.NewEventName("StarterSetUnlockBoardsAssignedEvent")
	unlockNPCAvatarsUnassignedEventName  = domain.NewEventName("StarterSetUnlockNPCAvatarsUnassignedEvent")
	unlockNPCAvatarsAssignedEventName    = domain.NewEventName("StarterSetUnlockNPCAvatarsAssignedEvent")
	publishedEventName                   = domain.NewEventName("StarterSetPublishedEvent")
	availabilityChangedEventName         = domain.NewEventName("StarterSetAvailabilityChangedEvent")
	deletedEventName                     = domain.NewEventName("StarterSetDeletedEvent")
	nameChangedEventName                 = domain.NewEventName("StarterSetNameChangedEvent")
)

// スターターセットのイベントは、変える面のタグを付ける（登録はすべての面と名簿のタグ、割り当てはそれぞれの一覧、
// 公開・使用不可はライフサイクルの状態と公開の枠、削除はライフサイクルの状態と名簿のタグ、名前の変更は名簿のタグ）。
// 割り当てた相手のタグは付けない（割り当てた相手が消えていれば、公開のときに断るため。core#227 の決定 G）
type Event interface {
	domain.Event
	isStarterSetEvent()
}

// 解放するプリセットデッキ・解放するボード・解放する NPC のアバターは空で始まる（既定の値が空なので、明示して持つ値が無い）。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230）
type RegisteredEvent struct {
	domain.EventMeta
	StarterSetID           ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isStarterSetEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		UnlockPresetDecksSpecTag(e.StarterSetID),
		UnlockBoardsSpecTag(e.StarterSetID),
		UnlockNPCAvatarsSpecTag(e.StarterSetID),
		LifecycleTag(e.StarterSetID),
		AvailabilityTag(e.StarterSetID),
		NameTag(e.Name),
		NameOwnerTag(e.StarterSetID),
	}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した解放するプリセットデッキ（今の一覧にあったもの）。割り当てと外すことをイベントに分けるのは、起きたことをそのまま残し、
// 前後の一覧を見比べずに読めるようにするため（コマンド・イベントの名前の決まり。core#87）
type UnlockPresetDecksUnassignedEvent struct {
	domain.EventMeta
	StarterSetID           ID
	PresetDeckIDs          []presetdeck.ID
	UnassignedByOperatorID operator.ID
}

func (*UnlockPresetDecksUnassignedEvent) isStarterSetEvent() {}

func (e *UnlockPresetDecksUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{UnlockPresetDecksSpecTag(e.StarterSetID)}
}

func (*UnlockPresetDecksUnassignedEvent) EventType() domain.EventName {
	return unlockPresetDecksUnassignedEventName
}

func (*UnlockPresetDecksUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockPresetDecksUnassignedEvent(
	meta domain.EventMeta, _ int, payload []byte,
) (domain.Event, error) {
	event := &UnlockPresetDecksUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた解放するプリセットデッキ（今の一覧に無かったもの）。一覧の後ろに足す（一覧の順は割り当てた順）
type UnlockPresetDecksAssignedEvent struct {
	domain.EventMeta
	StarterSetID         ID
	PresetDeckIDs        []presetdeck.ID
	AssignedByOperatorID operator.ID
}

func (*UnlockPresetDecksAssignedEvent) isStarterSetEvent() {}

func (e *UnlockPresetDecksAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{UnlockPresetDecksSpecTag(e.StarterSetID)}
}

func (*UnlockPresetDecksAssignedEvent) EventType() domain.EventName {
	return unlockPresetDecksAssignedEventName
}

func (*UnlockPresetDecksAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockPresetDecksAssignedEvent(
	meta domain.EventMeta, _ int, payload []byte,
) (domain.Event, error) {
	event := &UnlockPresetDecksAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した解放するボード。持ち方は UnlockPresetDecksUnassignedEvent と同じ
type UnlockBoardsUnassignedEvent struct {
	domain.EventMeta
	StarterSetID           ID
	BoardIDs               []board.ID
	UnassignedByOperatorID operator.ID
}

func (*UnlockBoardsUnassignedEvent) isStarterSetEvent() {}

func (e *UnlockBoardsUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{UnlockBoardsSpecTag(e.StarterSetID)}
}

func (*UnlockBoardsUnassignedEvent) EventType() domain.EventName {
	return unlockBoardsUnassignedEventName
}

func (*UnlockBoardsUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockBoardsUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &UnlockBoardsUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた解放するボード。持ち方は UnlockPresetDecksAssignedEvent と同じ
type UnlockBoardsAssignedEvent struct {
	domain.EventMeta
	StarterSetID         ID
	BoardIDs             []board.ID
	AssignedByOperatorID operator.ID
}

func (*UnlockBoardsAssignedEvent) isStarterSetEvent() {}

func (e *UnlockBoardsAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{UnlockBoardsSpecTag(e.StarterSetID)}
}

func (*UnlockBoardsAssignedEvent) EventType() domain.EventName {
	return unlockBoardsAssignedEventName
}

func (*UnlockBoardsAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockBoardsAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &UnlockBoardsAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した解放する NPC のアバター。持ち方は UnlockPresetDecksUnassignedEvent と同じ
type UnlockNPCAvatarsUnassignedEvent struct {
	domain.EventMeta
	StarterSetID           ID
	NPCAvatarIDs           []npcavatar.ID
	UnassignedByOperatorID operator.ID
}

func (*UnlockNPCAvatarsUnassignedEvent) isStarterSetEvent() {}

func (e *UnlockNPCAvatarsUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{UnlockNPCAvatarsSpecTag(e.StarterSetID)}
}

func (*UnlockNPCAvatarsUnassignedEvent) EventType() domain.EventName {
	return unlockNPCAvatarsUnassignedEventName
}

func (*UnlockNPCAvatarsUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockNPCAvatarsUnassignedEvent(
	meta domain.EventMeta, _ int, payload []byte,
) (domain.Event, error) {
	event := &UnlockNPCAvatarsUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた解放する NPC のアバター。持ち方は UnlockPresetDecksAssignedEvent と同じ
type UnlockNPCAvatarsAssignedEvent struct {
	domain.EventMeta
	StarterSetID         ID
	NPCAvatarIDs         []npcavatar.ID
	AssignedByOperatorID operator.ID
}

func (*UnlockNPCAvatarsAssignedEvent) isStarterSetEvent() {}

func (e *UnlockNPCAvatarsAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{UnlockNPCAvatarsSpecTag(e.StarterSetID)}
}

func (*UnlockNPCAvatarsAssignedEvent) EventType() domain.EventName {
	return unlockNPCAvatarsAssignedEventName
}

func (*UnlockNPCAvatarsAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockNPCAvatarsAssignedEvent(
	meta domain.EventMeta, _ int, payload []byte,
) (domain.Event, error) {
	event := &UnlockNPCAvatarsAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開した時点の姿をまるごと持つ（Snapshot）。公開するたびに出し、game に渡すものはこのイベントだけから作る（core#231）。
// 参照先は ID だけを持ち、参照先の中身は参照先の公開のイベントから読む
type PublishedEvent struct {
	domain.EventMeta
	StarterSetID          ID
	Name                  Name
	Availability          master.Availability
	PresetDeckIDs         []presetdeck.ID
	BoardIDs              []board.ID
	NPCAvatarIDs          []npcavatar.ID
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isStarterSetEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.StarterSetID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の使用可否を持つ。使用不可と使用可でイベントを分けないのは、持つ項目が同じで、値を変えるほかのイベントとそろうため（core#231）
type AvailabilityChangedEvent struct {
	domain.EventMeta
	StarterSetID        ID
	Availability        master.Availability
	ChangedByOperatorID operator.ID
}

func (*AvailabilityChangedEvent) isStarterSetEvent() {}

func (e *AvailabilityChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{AvailabilityTag(e.StarterSetID)}
}

func (*AvailabilityChangedEvent) EventType() domain.EventName {
	return availabilityChangedEventName
}

func (*AvailabilityChangedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetAvailabilityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &AvailabilityChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 割り当て（性能）のタグを付けないのは、削除の後に割り当ては読まれず（有るかはライフサイクルで見る）、書く理由が無いため。
// 削除は割り当てのタグを書かないが、画面が見た後に中身が変わっていれば断るために、読んで比べる。
// 公開したことが無いものだけ消せるので、公開のタグは付けない。名前を持つのは、名前のタグを中身から決め、
// 後でその名前を登録する操作に手放したことを見せるため
type DeletedEvent struct {
	domain.EventMeta
	StarterSetID        ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*DeletedEvent) isStarterSetEvent() {}

func (e *DeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.StarterSetID),
		NameTag(e.Name),
		NameOwnerTag(e.StarterSetID),
	}
}

func (*DeletedEvent) EventType() domain.EventName {
	return deletedEventName
}

func (*DeletedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このスターターセットの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	StarterSetID        ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isStarterSetEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.StarterSetID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.StarterSetID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
