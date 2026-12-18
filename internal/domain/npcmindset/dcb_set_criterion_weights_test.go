package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

func TestDecideSetCriterionWeights_ReplacesAllWeights(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	weights := aggressiveCriterionWeights(t)

	events := f.setCriterionWeights(t, weights, history...)

	require.Equal(t, []domain.Event{&npcmindset.CriterionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, CriterionWeights: weights,
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.CriterionWeightsSpecTag(f.id)}, events[0].WriteTags())
	require.Equal(t, weights, f.criterionWeights(t, then(history, events)...))
}

// 画面で見た revision を古くしないため
func TestDecideSetCriterionWeights_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	changed := then(draft, f.setCriterionWeights(t, aggressiveCriterionWeights(t), draft...))
	tests := map[string][]domain.Event{
		"same_as_registered": f.setCriterionWeights(t, npcmindset.DefaultCriterionWeights(), draft...),
		"same_after_change":  f.setCriterionWeights(t, aggressiveCriterionWeights(t), changed...),
	}
	for name, events := range tests {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, events)
		})
	}
}

func TestDecideSetCriterionWeights_RejectsWeightsThatDoNotMatchTheCriteria(t *testing.T) {
	f := newFixture(t)
	missing := npcmindset.DefaultCriterionWeights()
	delete(missing, npcmindset.CriterionRivalTotalMagic)
	extra := npcmindset.DefaultCriterionWeights()
	extra[unknownCriterion(t)] = npcmindsettest.Weight(t, 1)
	replaced := npcmindset.DefaultCriterionWeights()
	delete(replaced, npcmindset.CriterionRivalTotalMagic)
	replaced[unknownCriterion(t)] = npcmindsettest.Weight(t, 1)
	tests := map[string]npcmindset.CriterionWeights{
		"empty":                            npcmindsettest.CriterionWeights(t, nil),
		"nil":                              nil,
		"missing_criterion":                missing,
		"unknown_criterion":                extra,
		"unknown_criterion_instead_of_one": replaced,
	}
	for name, weights := range tests {
		t.Run(name, func(t *testing.T) {
			err := decideError(t, f.setCriterionWeightsCommand(weights), f.draft(t)...)

			require.ErrorIs(t, err, npcmindset.ErrCriterionWeightsMismatch)
		})
	}
}

func TestDecideSetCriterionWeights_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcmindset.ErrNPCMindsetNotFound},
		"deleted":      {history: fixture.deleted, want: npcmindset.ErrNPCMindsetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.setCriterionWeightsCommand(aggressiveCriterionWeights(t)), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
