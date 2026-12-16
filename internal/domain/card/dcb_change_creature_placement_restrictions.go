package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeCreaturePlacementRestrictionsBoundary(
	cardID ID,
) domain.Boundary[ChangeCreaturePlacementRestrictionsState] {
	return specBoundary(cardID, EvolveChangeCreaturePlacementRestrictions)
}

type ChangeCreaturePlacementRestrictionsCommand struct {
	CardID                ID
	PlacementRestrictions PlacementRestrictions
	ChangedByOperatorID   operator.ID
}

type ChangeCreaturePlacementRestrictionsState struct {
	Creature              bool
	PlacementRestrictions PlacementRestrictions
}

func EvolveChangeCreaturePlacementRestrictions(
	cardID ID, events []domain.RecordedEvent,
) (ChangeCreaturePlacementRestrictionsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return ChangeCreaturePlacementRestrictionsState{
		Creature:              creature,
		PlacementRestrictions: spec.PlacementRestrictions,
	}, err
}

func DecideChangeCreaturePlacementRestrictions(
	state ChangeCreaturePlacementRestrictionsState,
	cmd ChangeCreaturePlacementRestrictionsCommand,
	now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.PlacementRestrictions.Equal(cmd.PlacementRestrictions) {
		return nil, nil
	}
	event := &CreaturePlacementRestrictionsChangedEvent{
		EventMeta:             domain.NewEventMeta(now),
		CardID:                cmd.CardID,
		PlacementRestrictions: cmd.PlacementRestrictions,
		ChangedByOperatorID:   cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
