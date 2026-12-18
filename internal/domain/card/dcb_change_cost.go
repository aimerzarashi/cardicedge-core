package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type ChangeCostCommand struct {
	CardID              ID
	Cost                Cost
	ChangedByOperatorID operator.ID
}

func (c ChangeCostCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeCostCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeCostState struct {
	Lifecycle Lifecycle
	Cost      Cost
}

func (c ChangeCostCommand) Evolve(events []domain.RecordedEvent) (ChangeCostState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeCostState{}, err
	}
	current, specErr := evolveSpec(c.CardID, events)
	return ChangeCostState{Lifecycle: lifecycle, Cost: current.cost}, specErr
}

func (c ChangeCostCommand) Decide(state ChangeCostState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if state.Cost == c.Cost {
		return nil, nil
	}
	event := &CostChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Cost:                c.Cost,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
