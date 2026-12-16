package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func RegisterItemBoundary(cardID ID, name Name) domain.Boundary[RegisterItemState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (RegisterItemState, error) {
			return EvolveRegisterItem(cardID, name, events)
		},
	)
}

type RegisterItemCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

type RegisterItemState struct {
	Registered bool
	NameUsed   bool
}

func EvolveRegisterItem(cardID ID, name Name, events []domain.RecordedEvent) (RegisterItemState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return RegisterItemState{Registered: registered, NameUsed: nameUsed}, err
}

func DecideRegisterItem(
	state RegisterItemState, cmd RegisterItemCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &ItemRegisteredEvent{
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
