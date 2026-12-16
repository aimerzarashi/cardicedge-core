package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func RetireBoundary(cardID ID) domain.Boundary[RetireState] {
	return lifecycleBoundary(cardID, EvolveRetire)
}

// 使用不可にする（公開中から）。使用不可なら何も変えない。準備中からはできない
type RetireCommand struct {
	CardID              ID
	RetiredByOperatorID operator.ID
}

type RetireState struct {
	Status Status
}

func EvolveRetire(cardID ID, events []domain.RecordedEvent) (RetireState, error) {
	status, err := existingStatus(cardID, events)
	return RetireState{Status: status}, err
}

func DecideRetire(
	state RetireState, cmd RetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &RetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}
