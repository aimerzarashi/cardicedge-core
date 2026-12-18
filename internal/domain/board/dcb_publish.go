package board

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type PublishCommand struct {
	BoardID               ID
	PublishedByOperatorID operator.ID
}

// 公開はライフサイクルのタグだけを読む（レイアウト・既定のルールの変更と衝突させず、互いの revision も古くしない）
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.BoardID)}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	return nil
}

type PublishState struct {
	Lifecycle Lifecycle
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.BoardID, events)
	return PublishState{Lifecycle: lifecycle}, err
}

// 公開・使用不可はレイアウトを見ない（拠点・チェックポイント等の条件は、使うとき・選ぶときに確かめる。2026-12-12 オーナー。core#226）。
// 変わらない操作（公開中にもう一度公開する）は、画面の revision を古くしないためイベントを作らない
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
		BoardID:               c.BoardID,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
