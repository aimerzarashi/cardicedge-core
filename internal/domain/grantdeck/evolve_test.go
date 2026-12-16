package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

func TestEvolveGrantDeck_RejectsGrantDeckNotRegisteredOrDeleted(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	deleted := then(draft, f.delete(t, draft...))
	name := grantdecktest.Name(t, "水のデッキ")

	for _, history := range [][]domain.Event{nil, deleted} {
		_, setCounts := grantdeck.GrantDeckSetCardCountsBoundary(f.id, nil).Evolve(load(grantdeck.GrantDeckSetCardCountsBoundary(f.id, nil), history...))
		_, publish := grantdeck.GrantDeckPublishBoundary(f.id).Evolve(load(grantdeck.GrantDeckPublishBoundary(f.id), history...))
		_, retire := grantdeck.GrantDeckRetireBoundary(f.id).Evolve(load(grantdeck.GrantDeckRetireBoundary(f.id), history...))
		_, rename := grantdeck.GrantDeckRenameBoundary(f.id, name).Evolve(load(grantdeck.GrantDeckRenameBoundary(f.id, name), history...))
		_, deleteErr := grantdeck.GrantDeckDeleteBoundary(f.id).Evolve(load(grantdeck.GrantDeckDeleteBoundary(f.id), history...))

		require.ErrorIs(t, setCounts, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, publish, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, retire, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, rename, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, deleteErr, grantdeck.ErrGrantDeckNotFound)
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolveGrantDeck_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))
	history = then(history, f.publish(t, history...))

	cards, cardsErr := grantdeck.EvolveGrantDeckSetCardCounts(f.id, nil, recordedEvents(history...))
	status, statusErr := grantdeck.EvolveGrantDeckPublish(f.id, recordedEvents(history...))

	require.NoError(t, cardsErr)
	require.NoError(t, statusErr)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, cards.Cards)
	require.Equal(t, grantdeck.StatusPublished, status.Status)
}
