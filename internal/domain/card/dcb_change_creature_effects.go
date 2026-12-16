package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeCreatureEffectsBoundary(cardID ID) domain.Boundary[ChangeCreatureEffectsState] {
	return specBoundary(cardID, EvolveChangeCreatureEffects)
}

// 変えた後の並びの全体
type ChangeCreatureEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

type ChangeCreatureEffectsState struct {
	Creature bool
	Effects  effect.Effects
}

func EvolveChangeCreatureEffects(
	cardID ID, events []domain.RecordedEvent,
) (ChangeCreatureEffectsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return ChangeCreatureEffectsState{Creature: creature, Effects: spec.Effects}, err
}

func DecideChangeCreatureEffects(
	state ChangeCreatureEffectsState, cmd ChangeCreatureEffectsCommand, now time.Time,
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
	event := &CreatureEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effects:             cmd.Effects,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
