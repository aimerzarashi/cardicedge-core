package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeCreatureItemRestrictionsBoundary(cardID ID) domain.Boundary[ChangeCreatureItemRestrictionsState] {
	return specBoundary(cardID, EvolveChangeCreatureItemRestrictions)
}

type ChangeCreatureItemRestrictionsCommand struct {
	CardID              ID
	ItemRestrictions    ItemRestrictions
	ChangedByOperatorID operator.ID
}

type ChangeCreatureItemRestrictionsState struct {
	Creature         bool
	ItemRestrictions ItemRestrictions
}

func EvolveChangeCreatureItemRestrictions(
	cardID ID, events []domain.RecordedEvent,
) (ChangeCreatureItemRestrictionsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return ChangeCreatureItemRestrictionsState{
		Creature:         creature,
		ItemRestrictions: spec.ItemRestrictions,
	}, err
}

func DecideChangeCreatureItemRestrictions(
	state ChangeCreatureItemRestrictionsState, cmd ChangeCreatureItemRestrictionsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.ItemRestrictions.Equal(cmd.ItemRestrictions) {
		return nil, nil
	}
	event := &CreatureItemRestrictionsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		ItemRestrictions:    cmd.ItemRestrictions,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
