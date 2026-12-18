package starterset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName                 = domain.NewEventName("StarterSetRegisteredEvent")
	grantDecksUnassignedEventName       = domain.NewEventName("StarterSetGrantDecksUnassignedEvent")
	grantDecksAssignedEventName         = domain.NewEventName("StarterSetGrantDecksAssignedEvent")
	unlockBoardsUnassignedEventName     = domain.NewEventName("StarterSetUnlockBoardsUnassignedEvent")
	unlockBoardsAssignedEventName       = domain.NewEventName("StarterSetUnlockBoardsAssignedEvent")
	unlockNPCAvatarsUnassignedEventName = domain.NewEventName("StarterSetUnlockNPCAvatarsUnassignedEvent")
	unlockNPCAvatarsAssignedEventName   = domain.NewEventName("StarterSetUnlockNPCAvatarsAssignedEvent")
	publishedEventName                  = domain.NewEventName("StarterSetPublishedEvent")
	retiredEventName                    = domain.NewEventName("StarterSetRetiredEvent")
	deletedEventName                    = domain.NewEventName("StarterSetDeletedEvent")
	nameRegisteredEventName             = domain.NewEventName("StarterSetNameRegisteredEvent")
	nameChangedEventName                = domain.NewEventName("StarterSetNameChangedEvent")
)

// スターターセットのイベントは、変える面のタグを付ける（登録は 3 つの割り当て・ライフサイクルの状態、割り当てはそれぞれの一覧、
// 公開・使用不可はライフサイクルの状態と公開の枠、削除はライフサイクルの状態と名簿のタグ）。名前は名簿の事実
// （NameRegisteredEvent）なので持たない。割り当てた相手のタグは付けない（相手は公開中なら消せないため。core#227 の決定 G）
type Event interface {
	domain.Event
	isStarterSetEvent()
}

// 配るデッキ・解放するボード・解放する NPC のアバターは空で始まる（既定の値が空なので、明示して持つ値が無い）
type RegisteredEvent struct {
	domain.EventMeta
	StarterSetID           ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isStarterSetEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		GrantDecksSpecTag(e.StarterSetID),
		UnlockBoardsSpecTag(e.StarterSetID),
		UnlockNPCAvatarsSpecTag(e.StarterSetID),
		LifecycleTag(e.StarterSetID),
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

// 割り当てを外した配るデッキ（今の一覧にあったもの）。割り当てと外すことをイベントに分けるのは、起きたことをそのまま残し、
// 前後の一覧を見比べずに読めるようにするため（コマンド・イベントの名前の決まり。core#87）
type GrantDecksUnassignedEvent struct {
	domain.EventMeta
	StarterSetID           ID
	GrantDeckIDs           []grantdeck.ID
	UnassignedByOperatorID operator.ID
}

func (*GrantDecksUnassignedEvent) isStarterSetEvent() {}

func (e *GrantDecksUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{GrantDecksSpecTag(e.StarterSetID)}
}

func (*GrantDecksUnassignedEvent) EventType() domain.EventName {
	return grantDecksUnassignedEventName
}

func (*GrantDecksUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetGrantDecksUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDecksUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた配るデッキ（今の一覧に無かったもの）。一覧の後ろに足す（一覧の順は割り当てた順）
type GrantDecksAssignedEvent struct {
	domain.EventMeta
	StarterSetID         ID
	GrantDeckIDs         []grantdeck.ID
	AssignedByOperatorID operator.ID
}

func (*GrantDecksAssignedEvent) isStarterSetEvent() {}

func (e *GrantDecksAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{GrantDecksSpecTag(e.StarterSetID)}
}

func (*GrantDecksAssignedEvent) EventType() domain.EventName {
	return grantDecksAssignedEventName
}

func (*GrantDecksAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetGrantDecksAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GrantDecksAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した解放するボード。持ち方は GrantDecksUnassignedEvent と同じ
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

// 割り当てた解放するボード。持ち方は GrantDecksAssignedEvent と同じ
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

// 割り当てを外した解放する NPC のアバター。持ち方は GrantDecksUnassignedEvent と同じ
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

// 割り当てた解放する NPC のアバター。持ち方は GrantDecksAssignedEvent と同じ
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

// 公開の枠のタグも付ける（公開中は同時に MaxPublished まで。core#227 の決定 J）
type PublishedEvent struct {
	domain.EventMeta
	StarterSetID          ID
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isStarterSetEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.StarterSetID), PublicationTag()}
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

// 公開中からだけ移るので、いつも公開の枠を空ける。そのため公開の枠のタグも付ける
type RetiredEvent struct {
	domain.EventMeta
	StarterSetID        ID
	RetiredByOperatorID operator.ID
}

func (*RetiredEvent) isStarterSetEvent() {}

func (e *RetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.StarterSetID), PublicationTag()}
}

func (*RetiredEvent) EventType() domain.EventName {
	return retiredEventName
}

func (*RetiredEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 割り当て（性能）のタグを付けないのは、削除の後に割り当ては読まれず（有るかはライフサイクルで見る）、書く理由が無いため。
// 削除は割り当てのタグを書かないが、画面が見た後に中身が変わっていれば断るために、読んで比べる。
// 準備中だけ消せるので、公開の枠のタグは付けない。名前を持つのは、名前のタグを中身から決め、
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

// 名前の名簿に、この名前をこのスターターセットが使うと載せた事実
type NameRegisteredEvent struct {
	domain.EventMeta
	Name         Name
	StarterSetID ID
}

func (*NameRegisteredEvent) isStarterSetEvent() {}

// スターターセットのタグを付けないのは、名簿の操作と割り当て・状態の操作を衝突させないため
func (e *NameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NameTag(e.Name), NameOwnerTag(e.StarterSetID)}
}

func (*NameRegisteredEvent) EventType() domain.EventName {
	return nameRegisteredEventName
}

func (*NameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameRegisteredEvent{EventMeta: meta}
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
