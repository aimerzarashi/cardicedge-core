package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

func TestDecideSetActionWeights_ReplacesAllWeights(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	weights := aggressiveActionWeights(t)

	events := f.setActionWeights(t, weights, history...)

	require.Equal(t, []domain.Event{&npcmindset.ActionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, ActionWeights: weights, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.ActionWeightsSpecTag(f.id)}, events[0].WriteTags())
	require.Equal(t, weights, f.actionWeights(t, then(history, events)...))
}

// 画面で見た revision を古くしないため
func TestDecideSetActionWeights_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	changed := then(draft, f.setActionWeights(t, aggressiveActionWeights(t), draft...))
	tests := map[string][]domain.Event{
		"same_as_registered": f.setActionWeights(t, npcmindset.DefaultActionWeights(), draft...),
		"same_after_change":  f.setActionWeights(t, aggressiveActionWeights(t), changed...),
	}
	for name, events := range tests {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, events)
		})
	}
}

func TestDecideSetActionWeights_RejectsWeightsThatDoNotMatchTheActions(t *testing.T) {
	f := newFixture(t)
	missing := npcmindset.DefaultActionWeights()
	delete(missing, matchaction.ActionEndTurn)
	extra := npcmindset.DefaultActionWeights()
	extra[unknownAction(t)] = npcmindsettest.Weight(t, 1)
	replaced := npcmindset.DefaultActionWeights()
	delete(replaced, matchaction.ActionEndTurn)
	replaced[unknownAction(t)] = npcmindsettest.Weight(t, 1)
	tests := map[string]npcmindset.ActionWeights{
		"empty":                         npcmindsettest.ActionWeights(t, nil),
		"nil":                           nil,
		"missing_action":                missing,
		"unknown_action":                extra,
		"unknown_action_instead_of_one": replaced,
	}
	for name, weights := range tests {
		t.Run(name, func(t *testing.T) {
			err := decideError(t, f.setActionWeightsCommand(weights), f.draft(t)...)

			require.ErrorIs(t, err, npcmindset.ErrActionWeightsMismatch)
		})
	}
}

func TestDecideSetActionWeights_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.setActionWeightsCommand(aggressiveActionWeights(t)), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 状態を書き換えないよう、イベント・コマンドが持つ重みの map と状態の map は別にする
func TestDecideSetActionWeights_DoesNotShareTheMapWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	weights := aggressiveActionWeights(t)

	events := f.setActionWeights(t, weights, history...)
	after := f.actionWeights(t, then(history, events)...)
	weights[matchaction.ActionEndTurn] = npcmindsettest.Weight(t, 77)
	changed, ok := events[0].(*npcmindset.ActionWeightsChangedEvent)
	require.True(t, ok)
	changed.ActionWeights[matchaction.ActionRollDice] = npcmindsettest.Weight(t, 55)

	require.Equal(t, aggressiveActionWeights(t), after)
	require.Equal(t, npcmindset.DefaultActionWeights(), f.actionWeights(t, history...))
}
