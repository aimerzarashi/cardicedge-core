package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func checkRegistration(registered, nameUsed bool) error {
	if registered {
		return ErrInvalidCardState
	}
	if nameUsed {
		return ErrCardNameAlreadyRegistered
	}
	return nil
}

func nameRegistered(cardID ID, name Name, now time.Time) domain.Event {
	return &CardNameRegisteredEvent{
		EventMeta: domain.NewEventMeta(now),
		Name:      name,
		CardID:    cardID,
	}
}
