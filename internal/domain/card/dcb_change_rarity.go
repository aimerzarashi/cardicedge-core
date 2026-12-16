package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeRarityBoundary(cardID ID) domain.Boundary[ChangeRarityState] {
	return specBoundary(cardID, EvolveChangeRarity)
}

type ChangeRarityCommand struct {
	CardID              ID
	Rarity              Rarity
	ChangedByOperatorID operator.ID
}

type ChangeRarityState struct {
	Rarity Rarity
}

func EvolveChangeRarity(cardID ID, events []domain.RecordedEvent) (ChangeRarityState, error) {
	current, err := existingSpec(cardID, events)
	return ChangeRarityState{Rarity: current.rarity}, err
}

func DecideChangeRarity(
	state ChangeRarityState, cmd ChangeRarityCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Rarity == cmd.Rarity {
		return nil, nil
	}
	event := &RarityChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Rarity:              cmd.Rarity,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
