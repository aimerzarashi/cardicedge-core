package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func RegisterSpellBoundary(cardID ID, name Name) domain.Boundary[RegisterSpellState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (RegisterSpellState, error) {
			return EvolveRegisterSpell(cardID, name, events)
		},
	)
}

type RegisterSpellCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

type RegisterSpellState struct {
	Registered bool
	NameUsed   bool
}

func EvolveRegisterSpell(cardID ID, name Name, events []domain.RecordedEvent) (RegisterSpellState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return RegisterSpellState{Registered: registered, NameUsed: nameUsed}, err
}

func DecideRegisterSpell(
	state RegisterSpellState, cmd RegisterSpellCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &SpellRegisteredEvent{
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
