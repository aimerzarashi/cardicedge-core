package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 使用不可はライフサイクルのタグだけに書く（枚数の変更と衝突させず、互いの revision も古くしない）
func RetireBoundary(grantDeckID ID) domain.Boundary[RetireState] {
	return domain.NewBoundary(
		[]domain.Tag{LifecycleTag(grantDeckID)}, nil,
		func(events []domain.RecordedEvent) (RetireState, error) {
			return EvolveRetire(grantDeckID, events)
		},
	)
}

type RetireCommand struct {
	GrantDeckID         ID
	RetiredByOperatorID operator.ID
}

type RetireState struct {
	Status Status
}

func EvolveRetire(grantDeckID ID, events []domain.RecordedEvent) (RetireState, error) {
	status, err := existingStatus(grantDeckID, events)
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
		GrantDeckID:         cmd.GrantDeckID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}
