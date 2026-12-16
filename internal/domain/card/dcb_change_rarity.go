package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeRarityBoundary(cardID ID) domain.Boundary[CardChangeRarityState] {
	return specBoundary(cardID, EvolveCardChangeRarity)
}

type CardChangeRarityCommand struct {
	CardID              ID
	Rarity              Rarity
	ChangedByOperatorID operator.ID
}

type CardChangeRarityState struct {
	Rarity Rarity
}

func EvolveCardChangeRarity(cardID ID, events []domain.RecordedEvent) (CardChangeRarityState, error) {
	current, err := existingSpec(cardID, events)
	return CardChangeRarityState{Rarity: current.rarity}, err
}

func DecideCardChangeRarity(
	state CardChangeRarityState, cmd CardChangeRarityCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Rarity == cmd.Rarity {
		return nil, nil
	}
	event := &CardRarityChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Rarity:              cmd.Rarity,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
