package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeCostBoundary(cardID ID) domain.Boundary[ChangeCostState] {
	return specBoundary(cardID, EvolveChangeCost)
}

type ChangeCostCommand struct {
	CardID              ID
	Cost                Cost
	ChangedByOperatorID operator.ID
}

type ChangeCostState struct {
	Cost Cost
}

func EvolveChangeCost(cardID ID, events []domain.RecordedEvent) (ChangeCostState, error) {
	current, err := existingSpec(cardID, events)
	return ChangeCostState{Cost: current.cost}, err
}

func DecideChangeCost(
	state ChangeCostState, cmd ChangeCostCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Cost == cmd.Cost {
		return nil, nil
	}
	event := &CostChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Cost:                cmd.Cost,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
