package studiorule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

func TestDecideChangeBoardSpec_RecordsUnderBoardSpecTagOnly(t *testing.T) {
	f := newFixture(t)
	command := f.boardSpecCommand(t, 4, 16)

	events := f.changeBoardSpec(t, command, f.registered(t)...)

	require.Equal(t, []domain.Event{&studiorule.BoardSpecChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StudioRuleID: f.id, BoardSpec: command.Spec,
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{studiorule.BoardSpecTag(f.id)}, events[0].WriteTags())
}

func TestDecideChangeBoardSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)
	command := studiorule.ChangeBoardSpecCommand{
		StudioRuleID: f.id, Spec: studiorule.DefaultBoardSpec(), ChangedByOperatorID: f.operatorID,
	}

	events := f.changeBoardSpec(t, command, f.registered(t)...)

	require.Empty(t, events)
}

func TestDecideChangeBoardSpec_ComparesWithTheLatestChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	command := f.boardSpecCommand(t, 4, 16)
	history = then(history, f.changeBoardSpec(t, command, history...))

	events := f.changeBoardSpec(t, command, history...)

	require.Empty(t, events)
}

func TestDecideChangeBoardSpec_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.boardSpecCommand(t, 4, 16))

	require.ErrorIs(t, err, studiorule.ErrStudioRuleNotFound)
}

func TestChangeBoardSpecCommand_PositionIsTheLastBoardSpecChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changeBoardSpec(t, f.boardSpecCommand(t, 4, 16), history...))
	command := f.boardSpecCommand(t, 5, 10)
	loaded := load(command, history...)

	state, err := command.Evolve(loaded)

	require.NoError(t, err)
	require.Equal(t, boardSpecOf(t, 4, 16), state.Spec)
	require.Equal(t, int64(3), domain.LastPositionOf(command.RevisionTags(), loaded))
}
