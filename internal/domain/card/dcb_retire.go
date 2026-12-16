package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardRetireBoundary(cardID ID) domain.Boundary[CardRetireState] {
	return lifecycleBoundary(cardID, EvolveCardRetire)
}

// 使用不可にする（公開中から）。使用不可なら何も変えない。準備中からはできない
type CardRetireCommand struct {
	CardID              ID
	RetiredByOperatorID operator.ID
}

type CardRetireState struct {
	Status Status
}

func EvolveCardRetire(cardID ID, events []domain.RecordedEvent) (CardRetireState, error) {
	status, err := existingStatus(cardID, events)
	return CardRetireState{Status: status}, err
}

func DecideCardRetire(
	state CardRetireState, cmd CardRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &CardRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}
