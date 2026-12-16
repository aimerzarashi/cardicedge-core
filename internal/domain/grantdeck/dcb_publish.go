package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開はライフサイクルのタグだけに書く（枚数の変更と衝突させず、互いの revision も古くしない）
func PublishBoundary(grantDeckID ID) domain.Boundary[PublishState] {
	return domain.NewBoundary(
		[]domain.Tag{LifecycleTag(grantDeckID)}, nil,
		func(events []domain.RecordedEvent) (PublishState, error) {
			return EvolvePublish(grantDeckID, events)
		},
	)
}

type PublishCommand struct {
	GrantDeckID           ID
	PublishedByOperatorID operator.ID
}

type PublishState struct {
	Status Status
}

func EvolvePublish(grantDeckID ID, events []domain.RecordedEvent) (PublishState, error) {
	status, err := existingStatus(grantDeckID, events)
	return PublishState{Status: status}, err
}

// 公開・使用不可はカードの構成を見ない（card.DecidePublish と同じ）
func DecidePublish(
	state PublishState, cmd PublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		GrantDeckID:           cmd.GrantDeckID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
