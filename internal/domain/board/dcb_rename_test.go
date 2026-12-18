package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
)

// 名前を変えると、前の名前は手放され、ほかのボードが使える
func TestDecideRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "砂漠", history...)

	require.Equal(t, []domain.Event{&board.NameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: boardtest.Name(t, "草原"), Name: boardtest.Name(t, "砂漠"), BoardID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		board.NameTag(boardtest.Name(t, "草原")), board.NameTag(boardtest.Name(t, "砂漠")), board.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 31).register(t, "草原", then(history, events)...)
}

func TestDecideRename_RejectsNameUsedByAnotherBoard(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 31).register(t, "砂漠", history...))

	err := decideError(t, f.renameCommand(t, "砂漠"), history...)

	require.ErrorIs(t, err, board.ErrNameAlreadyRegistered)
}

func TestDecideRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "草原", f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideRename_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: unregistered, want: board.ErrBoardNotFound},
		"deleted":      {history: fixture.deleted, want: board.ErrBoardDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.renameCommand(t, "砂漠"), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
