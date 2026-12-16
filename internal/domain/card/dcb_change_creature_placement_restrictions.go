package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeCreaturePlacementRestrictionsBoundary(
	cardID ID,
) domain.Boundary[CardChangeCreaturePlacementRestrictionsState] {
	return specBoundary(cardID, EvolveCardChangeCreaturePlacementRestrictions)
}

type CardChangeCreaturePlacementRestrictionsCommand struct {
	CardID                ID
	PlacementRestrictions PlacementRestrictions
	ChangedByOperatorID   operator.ID
}

type CardChangeCreaturePlacementRestrictionsState struct {
	Creature              bool
	PlacementRestrictions PlacementRestrictions
}

func EvolveCardChangeCreaturePlacementRestrictions(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreaturePlacementRestrictionsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreaturePlacementRestrictionsState{
		Creature:              creature,
		PlacementRestrictions: spec.PlacementRestrictions,
	}, err
}

func DecideCardChangeCreaturePlacementRestrictions(
	state CardChangeCreaturePlacementRestrictionsState,
	cmd CardChangeCreaturePlacementRestrictionsCommand,
	now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.PlacementRestrictions.Equal(cmd.PlacementRestrictions) {
		return nil, nil
	}
	event := &CardCreaturePlacementRestrictionsChangedEvent{
		EventMeta:             domain.NewEventMeta(now),
		CardID:                cmd.CardID,
		PlacementRestrictions: cmd.PlacementRestrictions,
		ChangedByOperatorID:   cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
