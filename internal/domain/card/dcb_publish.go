package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardPublishBoundary(cardID ID) domain.Boundary[CardPublishState] {
	return lifecycleBoundary(cardID, EvolveCardPublish)
}

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type CardPublishCommand struct {
	CardID                ID
	PublishedByOperatorID operator.ID
}

// 公開・使用不可の State。ライフサイクルの状態だけを持ち、性能は持たない（状態をほかの情報と依存させない。core#223）
type CardPublishState struct {
	Status Status
}

func EvolveCardPublish(cardID ID, events []domain.RecordedEvent) (CardPublishState, error) {
	status, err := existingStatus(cardID, events)
	return CardPublishState{Status: status}, err
}

// 公開・使用不可は性能を見ない。効果の無いスペル等が使えるかは、使うもの・選ぶものを決めるときに確かめる
// （ライフサイクルの状態をほかの情報と依存させないため。2026-12-11 オーナー。core#223）
func DecideCardPublish(
	state CardPublishState, cmd CardPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &CardPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		CardID:                cmd.CardID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
