package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type RegisterSpellCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

func (c RegisterSpellCommand) RevisionTags() []domain.Tag {
	return registrationRevisionTags(c.CardID)
}

func (c RegisterSpellCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RegisterSpellState struct {
	Lifecycle Lifecycle
	NameUsed  bool
}

func (c RegisterSpellCommand) Evolve(events []domain.RecordedEvent) (RegisterSpellState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return RegisterSpellState{}, err
	}
	roster, rosterErr := evolveNameRoster(c.CardID, c.Name, events)
	return RegisterSpellState{Lifecycle: lifecycle, NameUsed: roster.used}, rosterErr
}

func (c RegisterSpellCommand) Decide(state RegisterSpellState, now time.Time) ([]domain.Event, error) {
	if err := checkRegistration(state.Lifecycle, state.NameUsed); err != nil {
		return nil, err
	}
	event := &SpellRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 c.CardID,
		PublicID:               c.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Effect:                 effect.NoSpellEffect(),
		RegisteredByOperatorID: c.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(c.CardID, c.Name, now)}, nil
}
