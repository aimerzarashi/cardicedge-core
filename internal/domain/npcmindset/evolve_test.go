package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregistered := npcmindset.Unregistered{}
	draft := npcmindset.Registered{Status: npcmindset.StatusDraft}
	published := npcmindset.Registered{Status: npcmindset.StatusPublished}
	retired := npcmindset.Registered{Status: npcmindset.StatusRetired}
	deleted := npcmindset.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    npcmindset.Lifecycle
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: unregistered},
		"draft":        {history: fixture.draft, want: draft},
		"published":    {history: fixture.published, want: published},
		"retired":      {history: fixture.retired, want: retired},
		"deleted":      {history: fixture.deleted, want: deleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			lifecycle, err := npcmindset.EvolveLifecycle(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, lifecycle)
		})
	}
}

func TestLifecycle_OnlyDeletedIsTerminal(t *testing.T) {
	require.False(t, npcmindset.Unregistered{}.IsTerminal())
	require.False(t, npcmindset.Registered{Status: npcmindset.StatusDraft}.IsTerminal())
	require.True(t, npcmindset.Deleted{}.IsTerminal())
}

// ほかのリソースが、思考パターンが使えるかを読むのに使う
func TestEvolveLifecycleStatus_ReportsWhetherTheNPCMindsetExists(t *testing.T) {
	f := newFixture(t)

	status, exists, err := npcmindset.EvolveLifecycleStatus(f.id, recordedEvents(f.published(t)...))
	_, deletedExists, deletedErr := npcmindset.EvolveLifecycleStatus(f.id, recordedEvents(f.deleted(t)...))
	_, unregisteredExists, unregisteredErr := npcmindset.EvolveLifecycleStatus(f.id, nil)

	require.NoError(t, err)
	require.True(t, exists)
	require.Equal(t, npcmindset.StatusPublished, status)
	require.NoError(t, deletedErr)
	require.False(t, deletedExists)
	require.NoError(t, unregisteredErr)
	require.False(t, unregisteredExists)
}

// 既定の重みを後から変えても、過去の登録のイベントから作る状態が変わらないことを、登録のイベントの値で確かめる
func TestEvolve_KeepsTheRegisteredWeights(t *testing.T) {
	f := newFixture(t)
	event := &npcmindset.RegisteredEvent{
		EventMeta:              domain.NewEventMeta(registeredAt),
		NPCMindsetID:           f.id,
		PublicID:               publicID,
		ActionWeights:          aggressiveActionWeights(t),
		CriterionWeights:       aggressiveCriterionWeights(t),
		RegisteredByOperatorID: f.operatorID,
	}

	require.Equal(t, aggressiveActionWeights(t), f.actionWeights(t, event))
	require.Equal(t, aggressiveCriterionWeights(t), f.criterionWeights(t, event))
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.setActionWeights(t, aggressiveActionWeights(t), history...))
	history = then(history, f.setCriterionWeights(t, aggressiveCriterionWeights(t), history...))
	history = then(history, f.publish(t, history...))
	recorded := recordedEvents(history...)

	actionWeights, actionErr := f.setActionWeightsCommand(nil).Evolve(recorded)
	criterionWeights, criterionErr := f.setCriterionWeightsCommand(nil).Evolve(recorded)
	published, publishedErr := f.publishCommand().Evolve(recorded)

	require.NoError(t, actionErr)
	require.NoError(t, criterionErr)
	require.NoError(t, publishedErr)
	require.Equal(t, aggressiveActionWeights(t), actionWeights.ActionWeights)
	require.Equal(t, aggressiveCriterionWeights(t), criterionWeights.CriterionWeights)
	require.Equal(t, npcmindset.Registered{Status: npcmindset.StatusPublished}, published.Lifecycle)
}
