package npcavatar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
)

// 名前を変えると、前の名前は手放され、ほかの NPC のアバターが使える
func TestDecideRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "森の番人", history...)

	require.Equal(t, []domain.Event{&npcavatar.NameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcavatartest.Name(t, "ゴリガン"), Name: npcavatartest.Name(t, "森の番人"),
		NPCAvatarID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.NameTag(npcavatartest.Name(t, "ゴリガン")), npcavatar.NameTag(npcavatartest.Name(t, "森の番人")),
		npcavatar.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "ゴリガン", then(history, events)...)
}

func TestDecideRename_RejectsNameUsedByAnotherNPCAvatar(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 51).register(t, "森の番人", history...))

	err := decideError(t, f.renameCommand(t, "森の番人"), history...)

	require.ErrorIs(t, err, npcavatar.ErrNameAlreadyRegistered)
}

func TestDecideRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "ゴリガン", f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideRename_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.renameCommand(t, "森の番人"), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
