package npcavatar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

func TestDecideRetire_RetiresAPublishedNPCAvatar(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	events := f.retire(t, published...)

	require.Equal(t, []domain.Event{
		&npcavatar.RetiredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, RetiredByOperatorID: f.operatorID},
	}, events)
	require.Equal(t, []domain.Tag{npcavatar.LifecycleTag(f.id)}, events[0].WriteTags())
	require.Equal(t, npcavatar.StatusRetired, f.status(t, then(published, events)...))
}

// 画面の revision を古くしないため
func TestDecideRetire_EmitsNothingWhenAlreadyRetired(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	events := f.retire(t, then(published, f.retire(t, published...))...)

	require.Empty(t, events)
}

func TestDecideRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.retireCommand(), f.draft(t)...)

	require.ErrorIs(t, err, npcavatar.ErrInvalidStatusTransition)
}

func TestDecideRetire_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcavatar.ErrNPCAvatarNotFound},
		"deleted":      {history: fixture.deleted, want: npcavatar.ErrNPCAvatarDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.retireCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
