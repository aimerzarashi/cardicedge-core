package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
)

func TestDecideRetire_RetiresThePublished(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	events := f.retire(t, published...)

	require.Equal(t, []domain.Event{&board.RetiredEvent{EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, RetiredByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{board.LifecycleTag(f.id)}, events[0].WriteTags())
	require.Equal(t, board.StatusRetired, f.status(t, then(published, events)...))
}

// 画面で見た revision を古くしないため
func TestDecideRetire_EmitsNothingWhenAlreadyRetired(t *testing.T) {
	f := newFixture(t)

	events := f.retire(t, f.retired(t)...)

	require.Empty(t, events)
}

func TestDecideRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.retireCommand(), f.draft(t)...)

	require.ErrorIs(t, err, board.ErrInvalidStatusTransition)
}

func TestDecideRetire_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.retireCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
