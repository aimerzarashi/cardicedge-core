package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

func TestEvolveLifecycle_FollowsTheEvents(t *testing.T) {
	unregisteredState := npcmindset.Unregistered{}
	registeredState := npcmindset.Registered{}
	deletedState := npcmindset.Deleted{}
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    npcmindset.Lifecycle
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: unregisteredState},
		"registered":   {history: fixture.draft, want: registeredState},
		// 公開はライフサイクルを変えない
		"published": {history: fixture.published, want: registeredState},
		"deleted":   {history: fixture.deleted, want: deletedState},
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
	require.False(t, npcmindset.Registered{}.IsTerminal())
	require.True(t, npcmindset.Deleted{}.IsTerminal())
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
	registered := npcmindset.Registered{}
	f := newFixture(t)
	other := f.other(t, 41)
	history := f.published(t)
	otherHistory := other.register(t, "侵略型")
	otherHistory = then(otherHistory, other.changeAvailability(t, master.AvailabilityUnavailable, otherHistory...))
	otherHistory = then(otherHistory, other.setActionWeights(t, aggressiveActionWeights(t), otherHistory...))
	recorded := recordedEvents(then(history, otherHistory)...)

	actionWeights, actionErr := f.setActionWeightsCommand(nil).Evolve(recorded)
	criterionWeights, criterionErr := f.setCriterionWeightsCommand(nil).Evolve(recorded)
	published, publishedErr := f.publishCommand().Evolve(recorded)

	require.NoError(t, actionErr)
	require.NoError(t, criterionErr)
	require.NoError(t, publishedErr)
	require.Equal(t, aggressiveActionWeights(t), actionWeights.ActionWeights)
	require.Equal(t, aggressiveCriterionWeights(t), criterionWeights.CriterionWeights)
	require.Equal(t, npcmindset.PublishState{
		Lifecycle:        registered,
		Availability:     master.AvailabilityAvailable,
		Name:             npcmindsettest.Name(t, "バランス"),
		ActionWeights:    aggressiveActionWeights(t),
		CriterionWeights: aggressiveCriterionWeights(t),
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

			reference, err := npcmindset.EvolvePublishReference(f.id, recordedEvents(tt.history(f, t)...))

			require.NoError(t, err)
			require.Equal(t, tt.want, reference)
		})
	}
}
