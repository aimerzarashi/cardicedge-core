package gamerule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

func TestDecideChangeMatchSpec_RecordsUnderMatchSpecTagOnly(t *testing.T) {
	f := newFixture(t)
	command := f.matchSpecCommand(t, 7)

	events := f.changeMatchSpec(t, command, f.registered(t)...)

	require.Equal(t, []domain.Event{&gamerule.MatchSpecChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GameRuleID: f.id, MatchSpec: command.Spec,
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{gamerule.MatchSpecTag(f.id)}, events[0].WriteTags())
}

func TestDecideChangeMatchSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)
	command := gamerule.ChangeMatchSpecCommand{
		GameRuleID: f.id, Spec: gamerule.DefaultMatchSpec(), ChangedByOperatorID: f.operatorID,
	}

	events := f.changeMatchSpec(t, command, f.registered(t)...)

	require.Empty(t, events)
}

func TestDecideChangeMatchSpec_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.matchSpecCommand(t, 7))

	require.ErrorIs(t, err, gamerule.ErrGameRuleNotFound)
}

// spec ごとにタグを分けるので、ほかの spec の変更は読まず、画面の revision と比べる位置も動かさない
func TestChangeMatchSpecCommand_IgnoresPlayerSpecChanges(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changePlayerSpec(t, f.playerSpecCommand(t, 3), history...))
	command := f.matchSpecCommand(t, 7)
	loaded := load(command, history...)

	state, err := command.Evolve(loaded)

	require.NoError(t, err)
	require.True(t, gamerule.DefaultMatchSpec().Equal(state.Spec))
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
}
