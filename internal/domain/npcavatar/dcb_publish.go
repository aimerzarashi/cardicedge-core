package npcavatar

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type PublishCommand struct {
	NPCAvatarID           ID
	PublishedByOperatorID operator.ID
}

// 公開はライフサイクルのタグだけを読む（割り当てと衝突させず、互いの revision も古くしない）
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.NPCAvatarID)}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	return nil
}

type PublishState struct {
	Lifecycle Lifecycle
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCAvatarID, events)
	return PublishState{Lifecycle: lifecycle}, err
}

// 公開に満たす条件は持たない（使うデッキが要るかは、使うとき・選ぶときに確かめる。core#226 の決定 H）。
// 変わらない操作（公開中にもう一度公開する）は、イベントを作らない（画面の revision を古くしないため）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	registered, lifecycleErr := requireRegistered(state.Lifecycle)
	if lifecycleErr != nil {
		return nil, lifecycleErr
	}
	_, changed, err := registered.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		NPCAvatarID:           c.NPCAvatarID,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
