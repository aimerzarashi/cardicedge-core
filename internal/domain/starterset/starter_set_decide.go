package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// 変えても同じになる操作（同じ一覧・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

// 登録は、スターターセットの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）
func DecideStarterSetRegister(
	state StarterSetRegisterState, cmd StarterSetRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidStarterSetState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&StarterSetRegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           cmd.StarterSetID,
			PublicID:               cmd.PublicID,
			RegisteredByOperatorID: cmd.RegisteredByOperatorID,
		},
		&StarterSetNameRegisteredEvent{
			EventMeta:    domain.NewEventMeta(now),
			Name:         cmd.Name,
			StarterSetID: cmd.StarterSetID,
		},
	}, nil
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。core#227 の決定 D）。
// 新しく割り当てる配布デッキ（今の一覧に無いもの）は公開中だけ（2026-12-14 オーナー。core#228）。今の一覧のものは、使用不可になっていても
// そのまま残せる。外す → 割り当てるの順に出す。並べ替えだけでは差が出ない（一覧の順は割り当てた順のまま）
func DecideStarterSetSetGrantDecks(
	state StarterSetSetGrantDecksState, cmd StarterSetSetGrantDecksCommand, now time.Time,
) ([]domain.Event, error) {
	if duplicated(cmd.GrantDeckIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(cmd.GrantDeckIDs, state.GrantDeckIDs)
	assigned := missingFrom(state.GrantDeckIDs, cmd.GrantDeckIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := unavailableAssignments(
		assigned, state.GrantDeckStatuses, grantdeck.StatusPublished,
	); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &StarterSetGrantDecksUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           cmd.StarterSetID,
			GrantDeckIDs:           unassigned,
			UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &StarterSetGrantDecksAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			StarterSetID:         cmd.StarterSetID,
			GrantDeckIDs:         assigned,
			AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 状態を見ない理由と出し方、新しく割り当てるものが公開中だけなのは DecideStarterSetSetGrantDecks と同じ
func DecideStarterSetSetUnlockBoards(
	state StarterSetSetUnlockBoardsState, cmd StarterSetSetUnlockBoardsCommand, now time.Time,
) ([]domain.Event, error) {
	if duplicated(cmd.BoardIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(cmd.BoardIDs, state.BoardIDs)
	assigned := missingFrom(state.BoardIDs, cmd.BoardIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := unavailableAssignments(
		assigned, state.BoardStatuses, board.StatusPublished,
	); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &StarterSetUnlockBoardsUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           cmd.StarterSetID,
			BoardIDs:               unassigned,
			UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &StarterSetUnlockBoardsAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			StarterSetID:         cmd.StarterSetID,
			BoardIDs:             assigned,
			AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 状態を見ない理由と出し方、新しく割り当てるものが公開中だけなのは DecideStarterSetSetGrantDecks と同じ
func DecideStarterSetSetUnlockNPCAvatars(
	state StarterSetSetUnlockNPCAvatarsState, cmd StarterSetSetUnlockNPCAvatarsCommand, now time.Time,
) ([]domain.Event, error) {
	if duplicated(cmd.NPCAvatarIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(cmd.NPCAvatarIDs, state.NPCAvatarIDs)
	assigned := missingFrom(state.NPCAvatarIDs, cmd.NPCAvatarIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := unavailableAssignments(
		assigned, state.NPCAvatarStatuses, npcavatar.StatusPublished,
	); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &StarterSetUnlockNPCAvatarsUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           cmd.StarterSetID,
			NPCAvatarIDs:           unassigned,
			UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &StarterSetUnlockNPCAvatarsAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			StarterSetID:         cmd.StarterSetID,
			NPCAvatarIDs:         assigned,
			AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 公開に満たす中身の条件は持たない（配るデッキが要るかは使うとき（配布の流れ）に確かめる。core#227 の決定 H）。
// 公開中は同時に MaxPublished までで、公開の枠（すべてのスターターセットの公開と使用不可）を読んで確かめる（決定 J）
func DecideStarterSetPublish(
	state StarterSetPublishState, cmd StarterSetPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	if len(state.PublishedStarterSetIDs) >= MaxPublished {
		return nil, ErrLimitReached
	}
	event := &StarterSetPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		StarterSetID:          cmd.StarterSetID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideStarterSetRetire(
	state StarterSetRetireState, cmd StarterSetRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	if !slices.Contains(state.PublishedStarterSetIDs, cmd.StarterSetID) {
		return nil, ErrInvalidStarterSetPublicationState
	}
	event := &StarterSetRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		StarterSetID:        cmd.StarterSetID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものは game に写して配っているため）。名前も手放す
func DecideStarterSetDelete(
	state StarterSetDeleteState, cmd StarterSetDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &StarterSetDeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		StarterSetID:        cmd.StarterSetID,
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
