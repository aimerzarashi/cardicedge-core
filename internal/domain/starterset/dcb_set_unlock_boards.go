package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 解放するボードの割り当て。SetUnlockPresetDecksCommand と同じ形
type SetUnlockBoardsCommand struct {
	StarterSetID        ID
	BoardIDs            []board.ID
	ChangedByOperatorID operator.ID
}

// 書くのは解放するボードのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る
func (c SetUnlockBoardsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StarterSetID), UnlockBoardsSpecTag(c.StarterSetID)}
}

// 割り当てるボードのライフサイクルと使用可否のタグ。読む理由は SetUnlockPresetDecksCommand と同じ
func (c SetUnlockBoardsCommand) ReferenceTags() []domain.Tag {
	tags := make([]domain.Tag, 0, 2*len(c.BoardIDs))
	for _, boardID := range c.BoardIDs {
		tags = append(tags, board.LifecycleTag(boardID), board.AvailabilityTag(boardID))
	}
	return tags
}

type SetUnlockBoardsState struct {
	Lifecycle Lifecycle
	// 今解放するボード（割り当てた順）
	BoardIDs []board.ID
	// 割り当てるボードのライフサイクルの状態（読むタグで読む）。登録していないボードは board.Unregistered
	BoardLifecycles map[board.ID]board.Lifecycle
	// 無い（登録していない・削除した）ものを除くのはライフサイクルの役目で、ここは使用可否だけを持つ
	BoardAvailabilities map[board.ID]master.Availability
}

func (c SetUnlockBoardsCommand) Evolve(events []domain.RecordedEvent) (SetUnlockBoardsState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return SetUnlockBoardsState{}, err
	}
	assigned, assignedErr := EvolveUnlockBoards(c.StarterSetID, events)
	if assignedErr != nil {
		return SetUnlockBoardsState{}, assignedErr
	}
	boardLifecycles := make(map[board.ID]board.Lifecycle, len(c.BoardIDs))
	boardAvailabilities := make(map[board.ID]master.Availability, len(c.BoardIDs))
	for _, boardID := range c.BoardIDs {
		boardLifecycle, boardErr := board.EvolveLifecycle(boardID, events)
		if boardErr != nil {
			return SetUnlockBoardsState{}, boardErr
		}
		boardLifecycles[boardID] = boardLifecycle
		boardAvailability, availabilityErr := board.EvolveAvailability(boardID, events)
		if availabilityErr != nil {
			return SetUnlockBoardsState{}, availabilityErr
		}
		boardAvailabilities[boardID] = boardAvailability
	}
	return SetUnlockBoardsState{
		Lifecycle:           lifecycle,
		BoardIDs:            assigned,
		BoardLifecycles:     boardLifecycles,
		BoardAvailabilities: boardAvailabilities,
	}, nil
}

// 解放するボードのタグを持つイベントを順に当てる。持ち方は EvolveUnlockPresetDecks と同じ
func EvolveUnlockBoards(starterSetID ID, events []domain.RecordedEvent) ([]board.ID, error) {
	var assigned []board.ID
	tag := UnlockBoardsSpecTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			assigned = nil
		case *UnlockBoardsUnassignedEvent:
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id board.ID) bool { return slices.Contains(e.BoardIDs, id) },
			)
		case *UnlockBoardsAssignedEvent:
			assigned = append(slices.Clone(assigned), e.BoardIDs...)
		default:
			return nil, ErrInvalidStarterSetState
		}
	}
	return assigned, nil
}

// 状態を見ない理由と出し方、新しく割り当てるものが使用可だけなのは SetUnlockPresetDecksCommand と同じ
func (c SetUnlockBoardsCommand) Decide(state SetUnlockBoardsState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if duplicated(c.BoardIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(c.BoardIDs, state.BoardIDs)
	assigned := missingFrom(state.BoardIDs, c.BoardIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := state.unavailable(assigned); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &UnlockBoardsUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           c.StarterSetID,
			BoardIDs:               unassigned,
			UnassignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &UnlockBoardsAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			StarterSetID:         c.StarterSetID,
			BoardIDs:             assigned,
			AssignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 使えないものの分け方は SetUnlockPresetDecksState.unavailable と同じ
func (s SetUnlockBoardsState) unavailable(assigned []board.ID) *AssignmentUnavailableError[board.ID] {
	var unavailable AssignmentUnavailableError[board.ID]
	for _, boardID := range assigned {
		_, registered := s.BoardLifecycles[boardID].(board.Registered)
		switch {
		case !registered:
			unavailable.NotFoundIDs = append(unavailable.NotFoundIDs, boardID)
		case s.BoardAvailabilities[boardID] != master.AvailabilityAvailable:
			unavailable.UnavailableIDs = append(unavailable.UnavailableIDs, boardID)
		}
	}
	if len(unavailable.NotFoundIDs) == 0 && len(unavailable.UnavailableIDs) == 0 {
		return nil
	}
	return &unavailable
}
