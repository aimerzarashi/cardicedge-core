package npcavatar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregistered := npcavatar.Unregistered{}
	draft := npcavatar.Registered{Status: npcavatar.StatusDraft}
	published := npcavatar.Registered{Status: npcavatar.StatusPublished}
	retired := npcavatar.Registered{Status: npcavatar.StatusRetired}
	deleted := npcavatar.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    npcavatar.Lifecycle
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

			lifecycle, err := npcavatar.EvolveLifecycle(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, lifecycle)
		})
	}
}

func TestLifecycle_OnlyDeletedIsTerminal(t *testing.T) {
	require.False(t, npcavatar.Unregistered{}.IsTerminal())
	require.False(t, npcavatar.Registered{Status: npcavatar.StatusDraft}.IsTerminal())
	require.True(t, npcavatar.Deleted{}.IsTerminal())
}

// ほかの NPC のアバターのライフサイクルのイベントが並んでも、自分のタグを持つイベントだけを当てる
func TestEvolveLifecycle_IgnoresOtherNPCAvatars(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), f.other(t, 51).published(t))

	lifecycle, err := npcavatar.EvolveLifecycle(f.id, recordedEvents(history...))

	require.NoError(t, err)
	require.Equal(t, npcavatar.Registered{Status: npcavatar.StatusDraft}, lifecycle)
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1))
	history = then(history, publishedMindsets(t, 2))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1), history...))
	history = then(history, f.setMindsets(t, f.setMindsetsCommand(t, 2), history...))
	history = then(history, f.publish(t, history...))
	recorded := recordedEvents(history...)

	decks, decksErr := f.setDecksCommand(t).Evolve(recorded)
	mindsets, mindsetsErr := f.setMindsetsCommand(t).Evolve(recorded)
	published, publishedErr := f.publishCommand().Evolve(recorded)

	require.NoError(t, decksErr)
	require.NoError(t, mindsetsErr)
	require.NoError(t, publishedErr)
	require.Equal(t, deckIDs(t, 1), decks.NPCDeckIDs)
	require.Equal(t, mindsetIDs(t, 2), mindsets.NPCMindsetIDs)
	require.Equal(t, npcavatar.Registered{Status: npcavatar.StatusPublished}, published.Lifecycle)
}
