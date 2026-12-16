package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開はライフサイクルのタグだけに書く（枚数の変更と衝突させず、互いの revision も古くしない）
func GrantDeckPublishBoundary(grantDeckID ID) domain.Boundary[GrantDeckPublishState] {
	return domain.NewBoundary(
		[]domain.Tag{GrantDeckLifecycleTag(grantDeckID)}, nil,
		func(events []domain.RecordedEvent) (GrantDeckPublishState, error) {
			return EvolveGrantDeckPublish(grantDeckID, events)
		},
	)
}

type GrantDeckPublishCommand struct {
	GrantDeckID           ID
	PublishedByOperatorID operator.ID
}

type GrantDeckPublishState struct {
	Status Status
}

func EvolveGrantDeckPublish(grantDeckID ID, events []domain.RecordedEvent) (GrantDeckPublishState, error) {
	status, err := existingStatus(grantDeckID, events)
	return GrantDeckPublishState{Status: status}, err
}

// 公開・使用不可はカードの構成を見ない（card.DecideCardPublish と同じ）
func DecideGrantDeckPublish(
	state GrantDeckPublishState, cmd GrantDeckPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &GrantDeckPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		GrantDeckID:           cmd.GrantDeckID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
