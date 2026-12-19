package starterset_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// 持ち方は解放するプリセットデッキと同じで、自分の割り当てのタグだけを書く
func TestDecideSetUnlockBoards_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedBoards(t, 1, 2, 3))
	history = then(history, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1, 2), history...))

	events := f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 2, 3), history...)

	require.Equal(t, []domain.Event{
		&starterset.UnlockBoardsUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 1),
			UnassignedByOperatorID: f.operatorID,
		},
		&starterset.UnlockBoardsAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 3),
			AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{starterset.UnlockBoardsSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, boardIDs(t, 2, 3), f.unlockBoards(t, then(history, events)...))
}

func TestDecideSetUnlockBoards_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.setUnlockBoardsCommand(t, 2, 2), f.draft(t)...)

	require.ErrorIs(t, err, starterset.ErrAssignmentDuplicated)
}

func TestDecideSetUnlockBoards_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)

	events := f.setUnlockBoards(t, f.setUnlockBoardsCommand(t), f.draft(t)...)

	require.Empty(t, events)
}

// 新しく割り当てるものは使用可だけで、公開したことが無くても入れられる（解放するプリセットデッキと同じ）
func TestDecideSetUnlockBoards_RejectsNewBoardsNotAvailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredBoards(t, 1))
	history = then(history, publishedBoards(t, 2, 4))
	history = then(history, unavailableBoards(t, 2))
	history = then(history, registeredBoards(t, 5))
	history = then(history, deletedBoards(t, 5))

	err := decideError(t, f.setUnlockBoardsCommand(t, 4, 3, 2, 1, 5), history...)

	unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[board.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrAssignmentUnavailable)
	require.Equal(t, boardIDs(t, 3, 5), unavailable.NotFoundIDs)
	require.Equal(t, boardIDs(t, 2), unavailable.UnavailableIDs)
}

func TestDecideSetUnlockBoards_AcceptsNewBoardsNeverPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredBoards(t, 1))

	events := f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), history...)

	require.Equal(t, []domain.Event{&starterset.UnlockBoardsAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 1),
		AssignedByOperatorID: f.operatorID,
	}}, events)
}

// 今の一覧のものは、使用不可になっていても残せる
func TestDecideSetUnlockBoards_KeepsBoardsAlreadyAssignedAfterTheyBecomeUnavailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedBoards(t, 1, 2))
	history = then(history, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), history...))
	history = then(history, unavailableBoards(t, 1))

	events := f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&starterset.UnlockBoardsAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, BoardIDs: boardIDs(t, 2),
		AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideSetUnlockBoards_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: noHistory, want: starterset.ErrStarterSetNotFound},
		"deleted":      {history: fixture.deleted, want: starterset.ErrStarterSetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.setUnlockBoardsCommand(t, 1), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 割り当てるボードのライフサイクルと使用可否のタグは読むだけ（理由は解放するプリセットデッキと同じ）
func TestSetUnlockBoardsCommand_ReadsTheBoardLifecycleAndAvailabilityWithoutWritingOrComparingThem(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredBoards(t, 1))
	history = then(history, unavailableBoards(t, 1))
	history = then(history, availableBoards(t, 1))
	command := f.setUnlockBoardsCommand(t, 1)
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	boardID := boardtest.ID(t, 1)
	require.Equal(t, domain.Versions{
		starterset.LifecycleTag(f.id):  1,
		board.LifecycleTag(boardID):    1,
		board.AvailabilityTag(boardID): 3,
	}, condition.Read)
	require.NotContains(t, events[0].WriteTags(), board.LifecycleTag(boardID))
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
}
