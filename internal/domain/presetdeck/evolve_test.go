package presetdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregistered := presetdeck.Unregistered{}
	draft := presetdeck.Registered{Status: presetdeck.StatusDraft}
	published := presetdeck.Registered{Status: presetdeck.StatusPublished}
	retired := presetdeck.Registered{Status: presetdeck.StatusRetired}
	deleted := presetdeck.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    presetdeck.Lifecycle
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: unregistered},
		"draft":        {history: fixture.draft, want: draft},
		"published":    {history: fixture.published, want: published},
		"retired": {
			history: func(f fixture, t *testing.T) []domain.Event {
				history := f.published(t)
				return then(history, f.retire(t, history...))
			},
			want: retired,
		},
		"deleted": {history: fixture.deleted, want: deleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			lifecycle, err := presetdeck.EvolveLifecycle(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, lifecycle)
		})
	}
}

func TestLifecycle_OnlyDeletedIsTerminal(t *testing.T) {
	require.False(t, presetdeck.Unregistered{}.IsTerminal())
	require.False(t, presetdeck.Registered{Status: presetdeck.StatusDraft}.IsTerminal())
	require.True(t, presetdeck.Deleted{}.IsTerminal())
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))
	history = then(history, f.publish(t, history...))
	recorded := recordedEvents(history...)

	cards, cardsErr := f.setCountsCommand(t, map[int64]int{1: 2}).Evolve(recorded)
	published, publishedErr := f.publishCommand().Evolve(recorded)

	require.NoError(t, cardsErr)
	require.NoError(t, publishedErr)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, cards.Cards)
	require.Equal(t, presetdeck.Registered{Status: presetdeck.StatusPublished}, published.Lifecycle)
}
