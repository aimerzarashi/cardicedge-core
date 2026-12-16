package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardRegisterSpellBoundary(cardID ID, name Name) domain.Boundary[CardRegisterSpellState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (CardRegisterSpellState, error) {
			return EvolveCardRegisterSpell(cardID, name, events)
		},
	)
}

type CardRegisterSpellCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

type CardRegisterSpellState struct {
	Registered bool
	NameUsed   bool
}

func EvolveCardRegisterSpell(cardID ID, name Name, events []domain.RecordedEvent) (CardRegisterSpellState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return CardRegisterSpellState{Registered: registered, NameUsed: nameUsed}, err
}

func DecideCardRegisterSpell(
	state CardRegisterSpellState, cmd CardRegisterSpellCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &CardSpellRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 cmd.CardID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Effect:                 effect.NoSpellEffect(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(cmd.CardID, cmd.Name, now)}, nil
}
