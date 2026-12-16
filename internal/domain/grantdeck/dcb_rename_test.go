package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

// 名前を変えると、前の名前は手放され、ほかの配布デッキが使える
func TestDecideGrantDeckRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "炎のデッキ", history...)

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: grantdecktest.Name(t, "火のデッキ"), Name: grantdecktest.Name(t, "炎のデッキ"), GrantDeckID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "火のデッキ")), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "炎のデッキ")), grantdeck.GrantDeckNameOwnerTag(f.id)}, events[0].Tags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

func TestDecideGrantDeckRename_RejectsNameUsedByAnotherGrantDeck(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 21).register(t, "水のデッキ", history...))
	name := grantdecktest.Name(t, "水のデッキ")

	_, err := grantdeck.DecideGrantDeckRename(evolve(t, grantdeck.GrantDeckRenameBoundary(f.id, name), history...), grantdeck.GrantDeckRenameCommand{GrantDeckID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}

func TestDecideGrantDeckRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "火のデッキ", f.draft(t)...)

	require.Empty(t, events)
}
