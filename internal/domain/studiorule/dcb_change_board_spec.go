package studiorule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 変えた後のボードの spec の全体
type ChangeBoardSpecCommand struct {
	StudioRuleID        ID
	Spec                BoardSpec
	ChangedByOperatorID operator.ID
}

func (c ChangeBoardSpecCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StudioRuleID), BoardSpecTag(c.StudioRuleID)}
}

func (c ChangeBoardSpecCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeBoardSpecState struct {
	Lifecycle Lifecycle
	Spec      BoardSpec
}

func (c ChangeBoardSpecCommand) Evolve(events []domain.RecordedEvent) (ChangeBoardSpecState, error) {
	lifecycle, err := EvolveLifecycle(c.StudioRuleID, events)
	if err != nil {
		return ChangeBoardSpecState{}, err
	}
	spec, specErr := EvolveBoardSpec(c.StudioRuleID, events)
	return ChangeBoardSpecState{Lifecycle: lifecycle, Spec: spec}, specErr
}

// 同じ値ならイベントを作らない（画面の revision を古くしないため）
func (c ChangeBoardSpecCommand) Decide(state ChangeBoardSpecState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrStudioRuleNotFound
	}
	if state.Spec == c.Spec {
		return nil, nil
	}
	event := &BoardSpecChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		StudioRuleID:        c.StudioRuleID,
		BoardSpec:           c.Spec,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
