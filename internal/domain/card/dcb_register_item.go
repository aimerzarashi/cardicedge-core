package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardRegisterItemBoundary(cardID ID, name Name) domain.Boundary[CardRegisterItemState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (CardRegisterItemState, error) {
			return EvolveCardRegisterItem(cardID, name, events)
		},
	)
}

type CardRegisterItemCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

type CardRegisterItemState struct {
	Registered bool
	NameUsed   bool
}

func EvolveCardRegisterItem(cardID ID, name Name, events []domain.RecordedEvent) (CardRegisterItemState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return CardRegisterItemState{Registered: registered, NameUsed: nameUsed}, err
}

func DecideCardRegisterItem(
	state CardRegisterItemState, cmd CardRegisterItemCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &CardItemRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 cmd.CardID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Category:               DefaultItemCategory,
		Effects:                effect.DefaultEffects(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(cmd.CardID, cmd.Name, now)}, nil
}
