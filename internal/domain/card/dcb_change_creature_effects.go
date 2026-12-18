package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 変えた後の並びの全体
type ChangeCreatureEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

func (c ChangeCreatureEffectsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeCreatureEffectsCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeCreatureEffectsState struct {
	Lifecycle Lifecycle
	Creature  bool
	Effects   effect.Effects
}

func (c ChangeCreatureEffectsCommand) Evolve(events []domain.RecordedEvent) (ChangeCreatureEffectsState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeCreatureEffectsState{}, err
	}
	spec, creature, specErr := evolveCreature(c.CardID, events)
	return ChangeCreatureEffectsState{Lifecycle: lifecycle, Creature: creature, Effects: spec.Effects}, specErr
}

func (c ChangeCreatureEffectsCommand) Decide(state ChangeCreatureEffectsState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Effects.Equal(c.Effects) {
		return nil, nil
	}
	if err := checkCreatureEffects(c.Effects); err != nil {
		return nil, err
	}
	event := &CreatureEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Effects:             c.Effects,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
