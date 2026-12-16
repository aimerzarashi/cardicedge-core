package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeCreatureItemRestrictionsBoundary(cardID ID) domain.Boundary[CardChangeCreatureItemRestrictionsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureItemRestrictions)
}

type CardChangeCreatureItemRestrictionsCommand struct {
	CardID              ID
	ItemRestrictions    ItemRestrictions
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureItemRestrictionsState struct {
	Creature         bool
	ItemRestrictions ItemRestrictions
}

func EvolveCardChangeCreatureItemRestrictions(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureItemRestrictionsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureItemRestrictionsState{
		Creature:         creature,
		ItemRestrictions: spec.ItemRestrictions,
	}, err
}

func DecideCardChangeCreatureItemRestrictions(
	state CardChangeCreatureItemRestrictionsState, cmd CardChangeCreatureItemRestrictionsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.ItemRestrictions.Equal(cmd.ItemRestrictions) {
		return nil, nil
	}
	event := &CardCreatureItemRestrictionsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		ItemRestrictions:    cmd.ItemRestrictions,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
