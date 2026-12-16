package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

func TestDecideGrantDeckRegister_MakesAnEmptyDraftWithTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "火のデッキ")

	require.Equal(t, []domain.Event{
		&grantdeck.GrantDeckRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID},
		&grantdeck.GrantDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), Name: grantdecktest.Name(t, "火のデッキ"), GrantDeckID: f.id},
	}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckSpecTag(f.id), grantdeck.GrantDeckLifecycleTag(f.id)}, events[0].Tags())
	require.Equal(t, grantdeck.StatusDraft, f.status(t, events...))
	require.Empty(t, f.cards(t, events...))
}

// 発行した ID の配布デッキがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideGrantDeckRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	name := grantdecktest.Name(t, "水のデッキ")

	_, err := grantdeck.DecideGrantDeckRegister(evolve(t, grantdeck.GrantDeckRegisterBoundary(f.id, name), f.draft(t)...), grantdeck.GrantDeckRegisterCommand{GrantDeckID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidGrantDeckState)
}

// 名前は状態によらずすべての配布デッキの中で一意で、正規化した名前で比べる
func TestDecideGrantDeckRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	name := grantdecktest.Name(t, "ＡＢＣ")

	_, err := grantdeck.DecideGrantDeckRegister(evolve(t, grantdeck.GrantDeckRegisterBoundary(other.id, name), f.register(t, "abc")...), grantdeck.GrantDeckRegisterCommand{GrantDeckID: other.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}
