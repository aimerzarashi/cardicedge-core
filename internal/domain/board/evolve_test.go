package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregisteredState := board.Unregistered{}
	registeredState := board.Registered{}
	deletedState := board.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    board.Lifecycle
	}{
		"unregistered": {history: unregistered, want: unregisteredState},
		"registered":   {history: fixture.draft, want: registeredState},
		// 公開はライフサイクルを変えない
		"published": {history: fixture.published, want: registeredState},
		"deleted":   {history: fixture.deleted, want: deletedState},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			lifecycle, err := board.EvolveLifecycle(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, lifecycle)
		})
	}
}

func TestLifecycle_OnlyDeletedIsTerminal(t *testing.T) {
	require.False(t, board.Unregistered{}.IsTerminal())
	require.False(t, board.Registered{}.IsTerminal())
	require.True(t, board.Deleted{}.IsTerminal())
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	registered := board.Registered{}
	f := newFixture(t)
	other := f.other(t, 31)
	history := f.published(t)
	otherHistory := other.register(t, "砂漠")
	otherHistory = then(otherHistory, other.changeAvailability(t, master.AvailabilityUnavailable, otherHistory...))
	otherHistory = then(otherHistory, other.changeLayout(t, lineLayout(t), otherHistory...))
	recorded := recordedEvents(then(history, otherHistory)...)

	layout, layoutErr := f.changeLayoutCommand(lineLayout(t)).Evolve(recorded)
	defaultRules, rulesErr := f.changeDefaultRulesCommand(initialDefaultRules(t)).Evolve(recorded)
	published, publishedErr := f.publishCommand().Evolve(recorded)

	require.NoError(t, layoutErr)
	require.NoError(t, rulesErr)
	require.NoError(t, publishedErr)
	require.Equal(t, richLayout(t), layout.Layout)
	require.Equal(t, publishedRules(t), defaultRules.DefaultRules)
	require.Equal(t, board.PublishState{
		Lifecycle:    registered,
		Availability: master.AvailabilityAvailable,
		Name:         boardtest.Name(t, "草原"),
		Layout:       richLayout(t),
		DefaultRules: publishedRules(t),
	}, published)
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
		"unregistered": {history: unregistered, want: neither},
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

			reference, err := board.EvolvePublishReference(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, reference)
		})
	}
}
