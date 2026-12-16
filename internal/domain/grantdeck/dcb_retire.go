package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 使用不可はライフサイクルのタグだけに書く（枚数の変更と衝突させず、互いの revision も古くしない）
func GrantDeckRetireBoundary(grantDeckID ID) domain.Boundary[GrantDeckRetireState] {
	return domain.NewBoundary(
		[]domain.Tag{GrantDeckLifecycleTag(grantDeckID)}, nil,
		func(events []domain.RecordedEvent) (GrantDeckRetireState, error) {
			return EvolveGrantDeckRetire(grantDeckID, events)
		},
	)
}

type GrantDeckRetireCommand struct {
	GrantDeckID         ID
	RetiredByOperatorID operator.ID
}

type GrantDeckRetireState struct {
	Status Status
}

func EvolveGrantDeckRetire(grantDeckID ID, events []domain.RecordedEvent) (GrantDeckRetireState, error) {
	status, err := existingStatus(grantDeckID, events)
	return GrantDeckRetireState{Status: status}, err
}

func DecideGrantDeckRetire(
	state GrantDeckRetireState, cmd GrantDeckRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &GrantDeckRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		GrantDeckID:         cmd.GrantDeckID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}
