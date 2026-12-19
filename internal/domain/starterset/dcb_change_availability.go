package starterset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type ChangeAvailabilityCommand struct {
	StarterSetID        ID
	Availability        master.Availability
	ChangedByOperatorID operator.ID
}

// 中身は読まない（中身の変更と衝突させず、互いの revision も古くしないため）
func (c ChangeAvailabilityCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StarterSetID), AvailabilityTag(c.StarterSetID)}
}

func (c ChangeAvailabilityCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeAvailabilityState struct {
	Lifecycle    Lifecycle
	Availability master.Availability
}

func (c ChangeAvailabilityCommand) Evolve(events []domain.RecordedEvent) (ChangeAvailabilityState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return ChangeAvailabilityState{}, err
	}
	availability, availabilityErr := EvolveAvailability(c.StarterSetID, events)
	return ChangeAvailabilityState{Lifecycle: lifecycle, Availability: availability}, availabilityErr
}

// 参照しているマスタがあっても断らない（参照する側が、公開するときと game で使うときに確かめるため。core#231）
func (c ChangeAvailabilityCommand) Decide(state ChangeAvailabilityState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if state.Availability == c.Availability {
		return nil, nil
	}
	event := &AvailabilityChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		StarterSetID:        c.StarterSetID,
		Availability:        c.Availability,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
