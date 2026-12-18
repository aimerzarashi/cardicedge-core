package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type ChangeCreatureElementsCommand struct {
	CardID              ID
	Elements            CreatureElements
	ChangedByOperatorID operator.ID
}

func (c ChangeCreatureElementsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeCreatureElementsCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeCreatureElementsState struct {
	Lifecycle Lifecycle
	Creature  bool
	Elements  CreatureElements
}

func (c ChangeCreatureElementsCommand) Evolve(events []domain.RecordedEvent) (ChangeCreatureElementsState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeCreatureElementsState{}, err
	}
	spec, creature, specErr := evolveCreature(c.CardID, events)
	return ChangeCreatureElementsState{Lifecycle: lifecycle, Creature: creature, Elements: spec.Elements}, specErr
}

func (c ChangeCreatureElementsCommand) Decide(
	state ChangeCreatureElementsState, now time.Time,
) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Elements.Equal(c.Elements) {
		return nil, nil
	}
	event := &CreatureElementsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Elements:            c.Elements,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
