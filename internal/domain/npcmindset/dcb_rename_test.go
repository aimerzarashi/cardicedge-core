package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

// 名前を変えると、前の名前は手放され、ほかの思考パターンが使える
func TestDecideRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "侵略型", history...)

	require.Equal(t, []domain.Event{&npcmindset.NameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcmindsettest.Name(t, "バランス"),
		Name: npcmindsettest.Name(t, "侵略型"), NPCMindsetID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.NameTag(npcmindsettest.Name(t, "バランス")), npcmindset.NameTag(npcmindsettest.Name(t, "侵略型")),
		npcmindset.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 41).register(t, "バランス", then(history, events)...)
}

func TestDecideRename_RejectsNameUsedByAnotherNPCMindset(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 41).register(t, "侵略型", history...))

	err := decideError(t, f.renameCommand(t, "侵略型"), history...)

	require.ErrorIs(t, err, npcmindset.ErrNameAlreadyRegistered)
}

func TestDecideRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "バランス", f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideRename_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcmindset.ErrNPCMindsetNotFound},
		"deleted":      {history: fixture.deleted, want: npcmindset.ErrNPCMindsetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.renameCommand(t, "侵略型"), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
