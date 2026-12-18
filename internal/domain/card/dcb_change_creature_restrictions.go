package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// アイテム制限と配置制限を、変えた後の全体で一緒に置き換える
type ChangeCreatureRestrictionsCommand struct {
	CardID                ID
	ItemRestrictions      ItemRestrictions
	PlacementRestrictions PlacementRestrictions
	ChangedByOperatorID   operator.ID
}

func (c ChangeCreatureRestrictionsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeCreatureRestrictionsCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeCreatureRestrictionsState struct {
	Lifecycle             Lifecycle
	Creature              bool
	ItemRestrictions      ItemRestrictions
	PlacementRestrictions PlacementRestrictions
}

func (c ChangeCreatureRestrictionsCommand) Evolve(
	events []domain.RecordedEvent,
) (ChangeCreatureRestrictionsState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeCreatureRestrictionsState{}, err
	}
	spec, creature, specErr := evolveCreature(c.CardID, events)
	return ChangeCreatureRestrictionsState{
		Lifecycle:             lifecycle,
		Creature:              creature,
		ItemRestrictions:      spec.ItemRestrictions,
		PlacementRestrictions: spec.PlacementRestrictions,
	}, specErr
}

func (c ChangeCreatureRestrictionsCommand) Decide(
	state ChangeCreatureRestrictionsState, now time.Time,
) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.ItemRestrictions.Equal(c.ItemRestrictions) && state.PlacementRestrictions.Equal(c.PlacementRestrictions) {
		return nil, nil
	}
	event := &CreatureRestrictionsChangedEvent{
		EventMeta:             domain.NewEventMeta(now),
		CardID:                c.CardID,
		ItemRestrictions:      c.ItemRestrictions,
		PlacementRestrictions: c.PlacementRestrictions,
		ChangedByOperatorID:   c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
