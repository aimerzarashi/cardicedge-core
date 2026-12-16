package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeCostBoundary(cardID ID) domain.Boundary[CardChangeCostState] {
	return specBoundary(cardID, EvolveCardChangeCost)
}

type CardChangeCostCommand struct {
	CardID              ID
	Cost                Cost
	ChangedByOperatorID operator.ID
}

type CardChangeCostState struct {
	Cost Cost
}

func EvolveCardChangeCost(cardID ID, events []domain.RecordedEvent) (CardChangeCostState, error) {
	current, err := existingSpec(cardID, events)
	return CardChangeCostState{Cost: current.cost}, err
}

func DecideCardChangeCost(
	state CardChangeCostState, cmd CardChangeCostCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Cost == cmd.Cost {
		return nil, nil
	}
	event := &CardCostChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Cost:                cmd.Cost,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
