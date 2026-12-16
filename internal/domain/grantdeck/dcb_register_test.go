package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

func TestDecideRegister_MakesAnEmptyDraftWithTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "火のデッキ")

	require.Equal(t, []domain.Event{
		&grantdeck.RegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID},
		&grantdeck.NameRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), Name: grantdecktest.Name(t, "火のデッキ"), GrantDeckID: f.id},
	}, events)
	require.Equal(t, []domain.Tag{grantdeck.SpecTag(f.id), grantdeck.LifecycleTag(f.id)}, events[0].Tags())
	require.Equal(t, grantdeck.StatusDraft, f.status(t, events...))
	require.Empty(t, f.cards(t, events...))
}

// 発行した ID の配布デッキがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	name := grantdecktest.Name(t, "水のデッキ")

	_, err := grantdeck.DecideRegister(evolve(t, grantdeck.RegisterBoundary(f.id, name), f.draft(t)...), grantdeck.RegisterCommand{GrantDeckID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidGrantDeckState)
}

// 名前は状態によらずすべての配布デッキの中で一意で、正規化した名前で比べる
func TestDecideRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	name := grantdecktest.Name(t, "ＡＢＣ")

	_, err := grantdeck.DecideRegister(evolve(t, grantdeck.RegisterBoundary(other.id, name), f.register(t, "abc")...), grantdeck.RegisterCommand{GrantDeckID: other.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}
