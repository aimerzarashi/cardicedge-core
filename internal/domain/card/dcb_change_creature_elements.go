package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeCreatureElementsBoundary(cardID ID) domain.Boundary[ChangeCreatureElementsState] {
	return specBoundary(cardID, EvolveChangeCreatureElements)
}

type ChangeCreatureElementsCommand struct {
	CardID              ID
	Elements            CreatureElements
	ChangedByOperatorID operator.ID
}

type ChangeCreatureElementsState struct {
	Creature bool
	Elements CreatureElements
}

func EvolveChangeCreatureElements(
	cardID ID, events []domain.RecordedEvent,
) (ChangeCreatureElementsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return ChangeCreatureElementsState{Creature: creature, Elements: spec.Elements}, err
}

func DecideChangeCreatureElements(
	state ChangeCreatureElementsState, cmd ChangeCreatureElementsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Elements.Equal(cmd.Elements) {
		return nil, nil
	}
	event := &CreatureElementsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Elements:            cmd.Elements,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
