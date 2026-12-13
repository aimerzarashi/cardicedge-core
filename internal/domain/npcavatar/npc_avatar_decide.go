package npcavatar

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 変えても同じになる操作（同じ一覧・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

func DecideNPCAvatarRegister(state NPCAvatarState, cmd NPCAvatarRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredNPCAvatar)
	if !ok {
		return nil, ErrInvalidNPCAvatarState
	}
	event := &NPCAvatarRegisteredEvent{EventMeta: domain.NewEventMeta(now), NPCAvatarID: s.ID, PublicID: cmd.PublicID, RegisteredByOperatorID: cmd.RegisteredByOperatorID}
	return []domain.Event{event}, nil
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。core#226 の決定 D）。
// 外す → 割り当てるの順に出す。並べ替えだけでは差が出ない（一覧の順は割り当てた順のまま）
func DecideNPCAvatarSetDecks(state NPCAvatarState, cmd NPCAvatarSetDecksCommand, now time.Time) ([]domain.Event, error) {
	avatar, ok := state.(NPCAvatarDecks)
	if !ok {
		return nil, ErrInvalidNPCAvatarState
	}
	if duplicated(cmd.NPCDeckIDs) {
		return nil, ErrAssignmentDuplicated
	}
	var events []domain.Event
	if unassigned := missingFrom(cmd.NPCDeckIDs, avatar.NPCDeckIDs); len(unassigned) > 0 {
		events = append(events, &NPCAvatarDecksUnassignedEvent{
			EventMeta: domain.NewEventMeta(now), NPCAvatarID: avatar.ID, NPCDeckIDs: unassigned, UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if assigned := missingFrom(avatar.NPCDeckIDs, cmd.NPCDeckIDs); len(assigned) > 0 {
		events = append(events, &NPCAvatarDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(now), NPCAvatarID: avatar.ID, NPCDeckIDs: assigned, AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 状態を見ない理由と出し方は DecideNPCAvatarSetDecks と同じ
func DecideNPCAvatarSetMindsets(state NPCAvatarState, cmd NPCAvatarSetMindsetsCommand, now time.Time) ([]domain.Event, error) {
	avatar, ok := state.(NPCAvatarMindsets)
	if !ok {
		return nil, ErrInvalidNPCAvatarState
	}
	if duplicated(cmd.NPCMindsetIDs) {
		return nil, ErrAssignmentDuplicated
	}
	var events []domain.Event
	if unassigned := missingFrom(cmd.NPCMindsetIDs, avatar.NPCMindsetIDs); len(unassigned) > 0 {
		events = append(events, &NPCAvatarMindsetsUnassignedEvent{
			EventMeta: domain.NewEventMeta(now), NPCAvatarID: avatar.ID, NPCMindsetIDs: unassigned, UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if assigned := missingFrom(avatar.NPCMindsetIDs, cmd.NPCMindsetIDs); len(assigned) > 0 {
		events = append(events, &NPCAvatarMindsetsAssignedEvent{
			EventMeta: domain.NewEventMeta(now), NPCAvatarID: avatar.ID, NPCMindsetIDs: assigned, AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 公開に満たす条件は持たない（使うデッキが要るかは、使うとき・選ぶときに確かめる。core#226 の決定 H）
func DecideNPCAvatarPublish(state NPCAvatarState, cmd NPCAvatarPublishCommand, now time.Time) ([]domain.Event, error) {
	avatar, ok := state.(NPCAvatarLifecycle)
	if !ok {
		return nil, ErrInvalidNPCAvatarState
	}
	_, changed, err := avatar.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCAvatarPublishedEvent{EventMeta: domain.NewEventMeta(now), NPCAvatarID: avatar.ID, PublishedByOperatorID: cmd.PublishedByOperatorID}
	return []domain.Event{event}, nil
}

func DecideNPCAvatarRetire(state NPCAvatarState, cmd NPCAvatarRetireCommand, now time.Time) ([]domain.Event, error) {
	avatar, ok := state.(NPCAvatarLifecycle)
	if !ok {
		return nil, ErrInvalidNPCAvatarState
	}
	_, changed, err := avatar.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCAvatarRetiredEvent{EventMeta: domain.NewEventMeta(now), NPCAvatarID: avatar.ID, RetiredByOperatorID: cmd.RetiredByOperatorID}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものはスターターセット等から使われうるため）。削除はすべての面を終えるので、使うデッキ・使う思考パターン・
// ライフサイクルの状態・名簿（消す NPC のアバターの持ち主のタグで読んだもの。名前も手放す）の 4 つを受け取る
func DecideNPCAvatarDelete(
	decks, mindsets, lifecycle NPCAvatarState, name NPCAvatarNameState, cmd NPCAvatarDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	avatar, ok := decks.(NPCAvatarDecks)
	if !ok || !name.Registered {
		return nil, ErrInvalidNPCAvatarState
	}
	if _, ok := mindsets.(NPCAvatarMindsets); !ok {
		return nil, ErrInvalidNPCAvatarState
	}
	status, ok := lifecycle.(NPCAvatarLifecycle)
	if !ok {
		return nil, ErrInvalidNPCAvatarState
	}
	if status.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &NPCAvatarDeletedEvent{EventMeta: domain.NewEventMeta(now), NPCAvatarID: avatar.ID, Name: name.Current, DeletedByOperatorID: cmd.DeletedByOperatorID}
	return []domain.Event{event}, nil
}

// items のうち base に無いものを、items の順で返す
func missingFrom[T comparable](base, items []T) []T {
	var missing []T
	for _, item := range items {
		if !slices.Contains(base, item) {
			missing = append(missing, item)
		}
	}
	return missing
}

func duplicated[T comparable](items []T) bool {
	seen := make(map[T]bool, len(items))
	for _, item := range items {
		if seen[item] {
			return true
		}
		seen[item] = true
	}
	return false
}
