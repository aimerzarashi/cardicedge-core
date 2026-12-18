package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 発行した ID が未登録でなければ、コードの誤り（ID は登録のたびに新しく発行する）
func checkRegistration(lifecycle Lifecycle, nameUsed bool) error {
	if _, ok := lifecycle.(Unregistered); !ok {
		return ErrInvalidCardState
	}
	if nameUsed {
		return ErrCardNameAlreadyRegistered
	}
	return nil
}

func nameRegistered(cardID ID, name Name, now time.Time) domain.Event {
	return &NameRegisteredEvent{
		EventMeta: domain.NewEventMeta(now),
		Name:      name,
		CardID:    cardID,
	}
}
