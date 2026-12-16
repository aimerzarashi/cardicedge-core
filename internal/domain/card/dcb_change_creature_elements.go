package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeCreatureElementsBoundary(cardID ID) domain.Boundary[CardChangeCreatureElementsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureElements)
}

type CardChangeCreatureElementsCommand struct {
	CardID              ID
	Elements            CreatureElements
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureElementsState struct {
	Creature bool
	Elements CreatureElements
}

func EvolveCardChangeCreatureElements(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureElementsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureElementsState{Creature: creature, Elements: spec.Elements}, err
}

func DecideCardChangeCreatureElements(
	state CardChangeCreatureElementsState, cmd CardChangeCreatureElementsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Elements.Equal(cmd.Elements) {
		return nil, nil
	}
	event := &CardCreatureElementsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Elements:            cmd.Elements,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
