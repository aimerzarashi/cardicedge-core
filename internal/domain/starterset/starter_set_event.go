package starterset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// スターターセットのイベントは、変える面のタグを付ける（登録は 3 つの割り当て・ライフサイクルの状態、割り当てはそれぞれの一覧、
// 公開・使用不可はライフサイクルの状態と公開の枠、削除は割り当て・ライフサイクルの状態と名簿のタグ）。名前は名簿の事実
// （StarterSetNameRegisteredEvent）なので持たない。割り当てた相手のタグは付けない（相手は公開中なら消せないため。core#227 の決定 G）
type StarterSetEvent interface {
	domain.Event
	isStarterSetEvent()
}

// 配るデッキ・解放するボード・解放する NPC のアバターは空で始まる（既定の値が空なので、明示して持つ値が無い）
type StarterSetRegisteredEvent struct {
	domain.EventMeta
	StarterSetID           ID
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

var starterSetRegisteredEventName = domain.NewEventName("StarterSetRegisteredEvent")

func (*StarterSetRegisteredEvent) isStarterSetEvent() {}

func (e *StarterSetRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetGrantDecksSpecTag(e.StarterSetID), StarterSetUnlockBoardsSpecTag(e.StarterSetID), StarterSetUnlockNPCAvatarsSpecTag(e.StarterSetID), StarterSetLifecycleTag(e.StarterSetID)}
}

func (*StarterSetRegisteredEvent) EventType() domain.EventName {
	return starterSetRegisteredEventName
}

func (*StarterSetRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した配るデッキ（今の一覧にあったもの）。割り当てと外すことをイベントに分けるのは、起きたことをそのまま残し、
// 前後の一覧を見比べずに読めるようにするため（コマンド・イベントの名前の決まり。core#87）
type StarterSetGrantDecksUnassignedEvent struct {
	domain.EventMeta
	StarterSetID           ID
	GrantDeckIDs           []grantdeck.ID
	UnassignedByOperatorID operator.ID
}

var starterSetGrantDecksUnassignedEventName = domain.NewEventName("StarterSetGrantDecksUnassignedEvent")

func (*StarterSetGrantDecksUnassignedEvent) isStarterSetEvent() {}

func (e *StarterSetGrantDecksUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetGrantDecksSpecTag(e.StarterSetID)}
}

func (*StarterSetGrantDecksUnassignedEvent) EventType() domain.EventName {
	return starterSetGrantDecksUnassignedEventName
}

func (*StarterSetGrantDecksUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetGrantDecksUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetGrantDecksUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた配るデッキ（今の一覧に無かったもの）。一覧の後ろに足す（一覧の順は割り当てた順）
type StarterSetGrantDecksAssignedEvent struct {
	domain.EventMeta
	StarterSetID         ID
	GrantDeckIDs         []grantdeck.ID
	AssignedByOperatorID operator.ID
}

var starterSetGrantDecksAssignedEventName = domain.NewEventName("StarterSetGrantDecksAssignedEvent")

func (*StarterSetGrantDecksAssignedEvent) isStarterSetEvent() {}

func (e *StarterSetGrantDecksAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetGrantDecksSpecTag(e.StarterSetID)}
}

func (*StarterSetGrantDecksAssignedEvent) EventType() domain.EventName {
	return starterSetGrantDecksAssignedEventName
}

func (*StarterSetGrantDecksAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetGrantDecksAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetGrantDecksAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した解放するボード。持ち方は StarterSetGrantDecksUnassignedEvent と同じ
type StarterSetUnlockBoardsUnassignedEvent struct {
	domain.EventMeta
	StarterSetID           ID
	BoardIDs               []board.ID
	UnassignedByOperatorID operator.ID
}

var starterSetUnlockBoardsUnassignedEventName = domain.NewEventName("StarterSetUnlockBoardsUnassignedEvent")

func (*StarterSetUnlockBoardsUnassignedEvent) isStarterSetEvent() {}

func (e *StarterSetUnlockBoardsUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetUnlockBoardsSpecTag(e.StarterSetID)}
}

func (*StarterSetUnlockBoardsUnassignedEvent) EventType() domain.EventName {
	return starterSetUnlockBoardsUnassignedEventName
}

func (*StarterSetUnlockBoardsUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockBoardsUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetUnlockBoardsUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた解放するボード。持ち方は StarterSetGrantDecksAssignedEvent と同じ
type StarterSetUnlockBoardsAssignedEvent struct {
	domain.EventMeta
	StarterSetID         ID
	BoardIDs             []board.ID
	AssignedByOperatorID operator.ID
}

var starterSetUnlockBoardsAssignedEventName = domain.NewEventName("StarterSetUnlockBoardsAssignedEvent")

func (*StarterSetUnlockBoardsAssignedEvent) isStarterSetEvent() {}

func (e *StarterSetUnlockBoardsAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetUnlockBoardsSpecTag(e.StarterSetID)}
}

func (*StarterSetUnlockBoardsAssignedEvent) EventType() domain.EventName {
	return starterSetUnlockBoardsAssignedEventName
}

func (*StarterSetUnlockBoardsAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockBoardsAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetUnlockBoardsAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てを外した解放する NPC のアバター。持ち方は StarterSetGrantDecksUnassignedEvent と同じ
type StarterSetUnlockNPCAvatarsUnassignedEvent struct {
	domain.EventMeta
	StarterSetID           ID
	NPCAvatarIDs           []npcavatar.ID
	UnassignedByOperatorID operator.ID
}

var starterSetUnlockNPCAvatarsUnassignedEventName = domain.NewEventName("StarterSetUnlockNPCAvatarsUnassignedEvent")

func (*StarterSetUnlockNPCAvatarsUnassignedEvent) isStarterSetEvent() {}

func (e *StarterSetUnlockNPCAvatarsUnassignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetUnlockNPCAvatarsSpecTag(e.StarterSetID)}
}

func (*StarterSetUnlockNPCAvatarsUnassignedEvent) EventType() domain.EventName {
	return starterSetUnlockNPCAvatarsUnassignedEventName
}

func (*StarterSetUnlockNPCAvatarsUnassignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockNPCAvatarsUnassignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetUnlockNPCAvatarsUnassignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 割り当てた解放する NPC のアバター。持ち方は StarterSetGrantDecksAssignedEvent と同じ
type StarterSetUnlockNPCAvatarsAssignedEvent struct {
	domain.EventMeta
	StarterSetID         ID
	NPCAvatarIDs         []npcavatar.ID
	AssignedByOperatorID operator.ID
}

var starterSetUnlockNPCAvatarsAssignedEventName = domain.NewEventName("StarterSetUnlockNPCAvatarsAssignedEvent")

func (*StarterSetUnlockNPCAvatarsAssignedEvent) isStarterSetEvent() {}

func (e *StarterSetUnlockNPCAvatarsAssignedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetUnlockNPCAvatarsSpecTag(e.StarterSetID)}
}

func (*StarterSetUnlockNPCAvatarsAssignedEvent) EventType() domain.EventName {
	return starterSetUnlockNPCAvatarsAssignedEventName
}

func (*StarterSetUnlockNPCAvatarsAssignedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetUnlockNPCAvatarsAssignedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetUnlockNPCAvatarsAssignedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開の枠のタグも付ける（公開中は同時に MaxPublished まで。core#227 の決定 J）
type StarterSetPublishedEvent struct {
	domain.EventMeta
	StarterSetID          ID
	PublishedByOperatorID operator.ID
}

var starterSetPublishedEventName = domain.NewEventName("StarterSetPublishedEvent")

func (*StarterSetPublishedEvent) isStarterSetEvent() {}

func (e *StarterSetPublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetLifecycleTag(e.StarterSetID), StarterSetPublicationTag()}
}

func (*StarterSetPublishedEvent) EventType() domain.EventName {
	return starterSetPublishedEventName
}

func (*StarterSetPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開中からだけ移るので、いつも公開の枠を空ける。そのため公開の枠のタグも付ける
type StarterSetRetiredEvent struct {
	domain.EventMeta
	StarterSetID        ID
	RetiredByOperatorID operator.ID
}

var starterSetRetiredEventName = domain.NewEventName("StarterSetRetiredEvent")

func (*StarterSetRetiredEvent) isStarterSetEvent() {}

func (e *StarterSetRetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StarterSetLifecycleTag(e.StarterSetID), StarterSetPublicationTag()}
}

func (*StarterSetRetiredEvent) EventType() domain.EventName {
	return starterSetRetiredEventName
}

func (*StarterSetRetiredEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、割り当て・ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 名前を持つ理由は npcmindset.NPCMindsetDeletedEvent と同じ。準備中だけ消せるので、公開の枠のタグは付けない
type StarterSetDeletedEvent struct {
	domain.EventMeta
	StarterSetID        ID
	Name                Name
	DeletedByOperatorID operator.ID
}

var starterSetDeletedEventName = domain.NewEventName("StarterSetDeletedEvent")

func (*StarterSetDeletedEvent) isStarterSetEvent() {}

func (e *StarterSetDeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		StarterSetGrantDecksSpecTag(e.StarterSetID), StarterSetUnlockBoardsSpecTag(e.StarterSetID), StarterSetUnlockNPCAvatarsSpecTag(e.StarterSetID), StarterSetLifecycleTag(e.StarterSetID),
		StarterSetNameTag(e.Name), StarterSetNameOwnerTag(e.StarterSetID),
	}
}

func (*StarterSetDeletedEvent) EventType() domain.EventName {
	return starterSetDeletedEventName
}

func (*StarterSetDeletedEvent) SchemaVersion() int {
	return 1
}

func decodeStarterSetDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StarterSetDeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
