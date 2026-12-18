package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type ChangeRarityCommand struct {
	CardID              ID
	Rarity              Rarity
	ChangedByOperatorID operator.ID
}

func (c ChangeRarityCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeRarityCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeRarityState struct {
	Lifecycle Lifecycle
	Rarity    Rarity
}

func (c ChangeRarityCommand) Evolve(events []domain.RecordedEvent) (ChangeRarityState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeRarityState{}, err
	}
	current, specErr := evolveSpec(c.CardID, events)
	return ChangeRarityState{Lifecycle: lifecycle, Rarity: current.rarity}, specErr
}

func (c ChangeRarityCommand) Decide(state ChangeRarityState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if state.Rarity == c.Rarity {
		return nil, nil
	}
	event := &RarityChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Rarity:              c.Rarity,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
