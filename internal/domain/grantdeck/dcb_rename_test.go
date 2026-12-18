package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

// 名前を変えると、前の名前は手放され、ほかの配布デッキが使える
func TestDecideRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "炎のデッキ", history...)

	require.Equal(t, []domain.Event{&grantdeck.NameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: grantdecktest.Name(t, "火のデッキ"), Name: grantdecktest.Name(t, "炎のデッキ"), GrantDeckID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{grantdeck.NameTag(grantdecktest.Name(t, "火のデッキ")), grantdeck.NameTag(grantdecktest.Name(t, "炎のデッキ")), grantdeck.NameOwnerTag(f.id)}, events[0].WriteTags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

func TestDecideRename_RejectsNameUsedByAnotherGrantDeck(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 21).register(t, "水のデッキ", history...))

	err := decideError(t, f.renameCommand(t, "水のデッキ"), history...)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}

func TestDecideRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "火のデッキ", f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideRename_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: grantdeck.ErrGrantDeckNotFound},
		"deleted":      {history: fixture.deleted, want: grantdeck.ErrGrantDeckDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.renameCommand(t, "水のデッキ"), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
