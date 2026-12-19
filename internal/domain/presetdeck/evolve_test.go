package presetdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregistered := presetdeck.Unregistered{}
	registered := presetdeck.Registered{}
	deleted := presetdeck.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    presetdeck.Lifecycle
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: unregistered},
		"registered":   {history: fixture.draft, want: registered},
		// 公開はライフサイクルを変えない
		"published": {history: fixture.published, want: registered},
		"deleted":   {history: fixture.deleted, want: deleted},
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
	require.False(t, presetdeck.Registered{}.IsTerminal())
	require.True(t, presetdeck.Deleted{}.IsTerminal())
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	registered := presetdeck.Registered{}
	f := newFixture(t)
	history := f.published(t)
	history = then(history, f.other(t, 21).changeAvailability(t, master.AvailabilityUnavailable, f.other(t, 21).register(t, "水のデッキ")...))
	history = then(history, unavailableCards(t, 1))

	state, err := f.publishCommand(t, 1, 2).Evolve(recordedEvents(history...))

	require.NoError(t, err)
	require.Equal(t, presetdeck.PublishState{
		Lifecycle:    registered,
		Availability: master.AvailabilityAvailable,
		Name:         presetdecktest.Name(t, "火のデッキ"),
		Cards:        map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 3), cardtest.ID(t, 2): f.quantity(t, 2)},
		MatchSpec:    f.matchSpec,
		CardReferences: map[card.ID]master.PublishReference{
			cardtest.ID(t, 1): {Available: false, Published: true},
			cardtest.ID(t, 2): {Available: true, Published: true},
		},
	}, state)
}

// 参照する側の公開から見た状態。削除したものは使用可と見ない
func TestEvolvePublishReference_FollowsTheEvents(t *testing.T) {
	neither := master.PublishReference{}
	availableOnly := master.PublishReference{Available: true}
	publishedOnly := master.PublishReference{Published: true}
	both := master.PublishReference{Available: true, Published: true}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    master.PublishReference
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: neither},
		"registered":   {history: fixture.draft, want: availableOnly},
		"published":    {history: fixture.published, want: both},
		"unavailable": {
			history: func(f fixture, t *testing.T) []domain.Event {
				history := f.published(t)
				return then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))
			},
			want: publishedOnly,
		},
		"deleted": {history: fixture.deleted, want: neither},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			reference, err := presetdeck.EvolvePublishReference(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, reference)
		})
	}
}
