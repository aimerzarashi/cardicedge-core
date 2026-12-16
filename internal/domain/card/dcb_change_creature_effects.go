package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeCreatureEffectsBoundary(cardID ID) domain.Boundary[CardChangeCreatureEffectsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureEffects)
}

// 変えた後の並びの全体
type CardChangeCreatureEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureEffectsState struct {
	Creature bool
	Effects  effect.Effects
}

func EvolveCardChangeCreatureEffects(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureEffectsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureEffectsState{Creature: creature, Effects: spec.Effects}, err
}

func DecideCardChangeCreatureEffects(
	state CardChangeCreatureEffectsState, cmd CardChangeCreatureEffectsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Effects.Equal(cmd.Effects) {
		return nil, nil
	}
	if err := checkCreatureEffects(cmd.Effects); err != nil {
		return nil, err
	}
	event := &CardCreatureEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effects:             cmd.Effects,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
