package npcavatar

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 変えても同じになる操作（同じ一覧・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

// 登録は、NPC のアバターの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）
func DecideNPCAvatarRegister(
	state NPCAvatarRegisterState, cmd NPCAvatarRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidNPCAvatarState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&NPCAvatarRegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCAvatarID:            cmd.NPCAvatarID,
			PublicID:               cmd.PublicID,
			RegisteredByOperatorID: cmd.RegisteredByOperatorID,
		},
		&NPCAvatarNameRegisteredEvent{
			EventMeta:   domain.NewEventMeta(now),
			Name:        cmd.Name,
			NPCAvatarID: cmd.NPCAvatarID,
		},
	}, nil
}

// ライフサイクルの状態によらず変えられ、NPC のアバターの状態を見ない（状態をほかの情報と依存させないため。core#226 の決定 D）。
// 新しく割り当てるデッキ（今の一覧に無いデッキ）は公開中だけ（2026-12-14 オーナー。core#228）。今の一覧のデッキは、使用不可になっていても
// そのまま残せる（外さずに、ほかのデッキだけを変えられるように）。
// 外す → 割り当てるの順に出す。並べ替えだけでは差が出ない（一覧の順は割り当てた順のまま）
func DecideNPCAvatarSetDecks(
	state NPCAvatarSetDecksState, cmd NPCAvatarSetDecksCommand, now time.Time,
) ([]domain.Event, error) {
	if duplicated(cmd.NPCDeckIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(cmd.NPCDeckIDs, state.NPCDeckIDs)
	assigned := missingFrom(state.NPCDeckIDs, cmd.NPCDeckIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := unavailableAssignments(
		assigned, state.NPCDeckStatuses, npcdeck.StatusPublished,
	); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &NPCAvatarDecksUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCAvatarID:            cmd.NPCAvatarID,
			NPCDeckIDs:             unassigned,
			UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &NPCAvatarDecksAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			NPCAvatarID:          cmd.NPCAvatarID,
			NPCDeckIDs:           assigned,
			AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 状態を見ない理由と出し方、新しく割り当てるものが公開中だけなのは DecideNPCAvatarSetDecks と同じ
func DecideNPCAvatarSetMindsets(
	state NPCAvatarSetMindsetsState, cmd NPCAvatarSetMindsetsCommand, now time.Time,
) ([]domain.Event, error) {
	if duplicated(cmd.NPCMindsetIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(cmd.NPCMindsetIDs, state.NPCMindsetIDs)
	assigned := missingFrom(state.NPCMindsetIDs, cmd.NPCMindsetIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := unavailableAssignments(
		assigned, state.NPCMindsetStatuses, npcmindset.StatusPublished,
	); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &NPCAvatarMindsetsUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCAvatarID:            cmd.NPCAvatarID,
			NPCMindsetIDs:          unassigned,
			UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &NPCAvatarMindsetsAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			NPCAvatarID:          cmd.NPCAvatarID,
			NPCMindsetIDs:        assigned,
			AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 公開に満たす条件は持たない（使うデッキが要るかは、使うとき・選ぶときに確かめる。core#226 の決定 H）
func DecideNPCAvatarPublish(
	state NPCAvatarPublishState, cmd NPCAvatarPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCAvatarPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		NPCAvatarID:           cmd.NPCAvatarID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideNPCAvatarRetire(
	state NPCAvatarRetireState, cmd NPCAvatarRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCAvatarRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCAvatarID:         cmd.NPCAvatarID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものはスターターセット等から使われうるため）。名前も手放す
func DecideNPCAvatarDelete(
	state NPCAvatarDeleteState, cmd NPCAvatarDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &NPCAvatarDeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCAvatarID:         cmd.NPCAvatarID,
		Name:                state.Name,
		DeletedByOperatorID: cmd.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 新しく割り当てるもの（assigned。割り当てる一覧の順）のうち、状態の表に無いもの（無い・削除した）と、公開中でないもの。
// 使えないものが無ければ nil
func unavailableAssignments[I, S comparable](
	assigned []I, statuses map[I]S, published S,
) *AssignmentUnavailableError[I] {
	var unavailable AssignmentUnavailableError[I]
	for _, id := range assigned {
		status, ok := statuses[id]
		switch {
		case !ok:
			unavailable.NotFoundIDs = append(unavailable.NotFoundIDs, id)
		case status != published:
			unavailable.UnavailableIDs = append(unavailable.UnavailableIDs, id)
		}
	}
	if len(unavailable.NotFoundIDs) == 0 && len(unavailable.UnavailableIDs) == 0 {
		return nil
	}
	return &unavailable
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
