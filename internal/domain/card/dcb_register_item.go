package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type RegisterItemCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

func (c RegisterItemCommand) RevisionTags() []domain.Tag {
	return registrationRevisionTags(c.CardID)
}

func (c RegisterItemCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RegisterItemState struct {
	Lifecycle Lifecycle
	NameUsed  bool
}

func (c RegisterItemCommand) Evolve(events []domain.RecordedEvent) (RegisterItemState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return RegisterItemState{}, err
	}
	roster, rosterErr := evolveNameRoster(c.CardID, c.Name, events)
	return RegisterItemState{Lifecycle: lifecycle, NameUsed: roster.used}, rosterErr
}

func (c RegisterItemCommand) Decide(state RegisterItemState, now time.Time) ([]domain.Event, error) {
	if err := checkRegistration(state.Lifecycle, state.NameUsed); err != nil {
		return nil, err
	}
	event := &ItemRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 c.CardID,
		PublicID:               c.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Category:               DefaultItemCategory,
		Effects:                effect.DefaultEffects(),
		RegisteredByOperatorID: c.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(c.CardID, c.Name, now)}, nil
}
