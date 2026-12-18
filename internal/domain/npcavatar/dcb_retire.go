package npcavatar

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type RetireCommand struct {
	NPCAvatarID         ID
	RetiredByOperatorID operator.ID
}

// 使用不可もライフサイクルのタグだけを読む（割り当てと衝突させず、互いの revision も古くしない）
func (c RetireCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.NPCAvatarID)}
}

func (c RetireCommand) ReferenceTags() []domain.Tag {
	return nil
}

type RetireState struct {
	Lifecycle Lifecycle
}

func (c RetireCommand) Evolve(events []domain.RecordedEvent) (RetireState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCAvatarID, events)
	return RetireState{Lifecycle: lifecycle}, err
}

func (c RetireCommand) Decide(state RetireState, now time.Time) ([]domain.Event, error) {
	registered, lifecycleErr := requireRegistered(state.Lifecycle)
	if lifecycleErr != nil {
		return nil, lifecycleErr
	}
	_, changed, err := registered.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &RetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCAvatarID:         c.NPCAvatarID,
		RetiredByOperatorID: c.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}
