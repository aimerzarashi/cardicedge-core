package gamerule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

func TestDecideChangePlayerSpec_RecordsUnderPlayerSpecTagOnly(t *testing.T) {
	f := newFixture(t)
	command := f.playerSpecCommand(t, 3)

	events := f.changePlayerSpec(t, command, f.registered(t)...)

	require.Equal(t, []domain.Event{&gamerule.PlayerSpecChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GameRuleID: f.id, PlayerSpec: command.Spec,
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{gamerule.PlayerSpecTag(f.id)}, events[0].WriteTags())
}

func TestDecideChangePlayerSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)
	command := gamerule.ChangePlayerSpecCommand{
		GameRuleID: f.id, Spec: gamerule.DefaultPlayerSpec(), ChangedByOperatorID: f.operatorID,
	}

	events := f.changePlayerSpec(t, command, f.registered(t)...)

	require.Empty(t, events)
}

func TestDecideChangePlayerSpec_ComparesWithTheLatestChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	command := f.playerSpecCommand(t, 3)
	history = then(history, f.changePlayerSpec(t, command, history...))

	events := f.changePlayerSpec(t, command, history...)

	require.Empty(t, events)
}

func TestDecideChangePlayerSpec_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.playerSpecCommand(t, 3))

	require.ErrorIs(t, err, gamerule.ErrGameRuleNotFound)
}

func TestChangePlayerSpecCommand_PositionIsTheLastPlayerSpecChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changePlayerSpec(t, f.playerSpecCommand(t, 3), history...))
	history = then(history, f.changeMatchSpec(t, f.matchSpecCommand(t, 7), history...))
	command := f.playerSpecCommand(t, 4)
	loaded := load(command, history...)

	state, err := command.Evolve(loaded)

	require.NoError(t, err)
	require.Equal(t, 3, state.Spec.MaxDecks.Int())
	require.Equal(t, int64(3), domain.LastPositionOf(command.RevisionTags(), loaded))
}
