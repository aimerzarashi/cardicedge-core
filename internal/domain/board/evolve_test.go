package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	notRegistered := board.Unregistered{}
	draft := board.Registered{Status: board.StatusDraft}
	published := board.Registered{Status: board.StatusPublished}
	retired := board.Registered{Status: board.StatusRetired}
	deleted := board.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    board.Lifecycle
	}{
		"unregistered": {history: unregistered, want: notRegistered},
		"draft":        {history: fixture.draft, want: draft},
		"published":    {history: fixture.published, want: published},
		"retired":      {history: fixture.retired, want: retired},
		"deleted":      {history: fixture.deleted, want: deleted},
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
	require.False(t, board.Registered{Status: board.StatusDraft}.IsTerminal())
	require.True(t, board.Deleted{}.IsTerminal())
}

func TestEvolveLifecycleStatus_ReportsWhetherTheBoardExists(t *testing.T) {
	f := newFixture(t)

	status, exists, err := board.EvolveLifecycleStatus(f.id, recordedEvents(f.published(t)...))
	_, deletedExists, deletedErr := board.EvolveLifecycleStatus(f.id, recordedEvents(f.deleted(t)...))
	_, unregisteredExists, unregisteredErr := board.EvolveLifecycleStatus(f.id, nil)

	require.NoError(t, err)
	require.True(t, exists)
	require.Equal(t, board.StatusPublished, status)
	require.NoError(t, deletedErr)
	require.False(t, deletedExists)
	require.NoError(t, unregisteredErr)
	require.False(t, unregisteredExists)
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.changeLayout(t, lineLayout(t), history...))
	rules := boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40)
	history = then(history, f.changeDefaultRules(t, rules, history...))
	history = then(history, f.publish(t, history...))
	recorded := recordedEvents(history...)

	layout, layoutErr := f.changeLayoutCommand(lineLayout(t)).Evolve(recorded)
	defaultRules, rulesErr := f.changeDefaultRulesCommand(rules).Evolve(recorded)
	published, publishedErr := f.publishCommand().Evolve(recorded)

	require.NoError(t, layoutErr)
	require.NoError(t, rulesErr)
	require.NoError(t, publishedErr)
	require.Equal(t, lineLayout(t), layout.Layout)
	require.Equal(t, rules, defaultRules.DefaultRules)
	require.Equal(t, board.Registered{Status: board.StatusPublished}, published.Lifecycle)
}
