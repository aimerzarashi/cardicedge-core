package starterset_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

// 名前を変えると、前の名前は手放され、ほかのスターターセットが使える
func TestDecideRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "別のセット", history...)

	require.Equal(t, []domain.Event{&starterset.NameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: startersettest.Name(t, "スターターセット"),
		Name: startersettest.Name(t, "別のセット"), StarterSetID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		starterset.NameTag(startersettest.Name(t, "スターターセット")), starterset.NameTag(startersettest.Name(t, "別のセット")),
		starterset.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "スターターセット", then(history, events)...)
}

func TestDecideRename_RejectsNameUsedByAnotherStarterSet(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 51).register(t, "別のセット", history...))

	err := decideError(t, f.renameCommand(t, "別のセット"), history...)

	require.ErrorIs(t, err, starterset.ErrNameAlreadyRegistered)
}

func TestDecideRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "スターターセット", f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideRename_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.renameCommand(t, "別のセット"), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
