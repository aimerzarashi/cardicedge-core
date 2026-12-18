package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type PublishCommand struct {
	CardID                ID
	PublishedByOperatorID operator.ID
}

// 公開・使用不可はライフサイクルのタグだけを読み、性能は読まない（性能の変更と衝突させず、互いの revision も古くしない。core#223）
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID)}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	return nil
}

type PublishState struct {
	Lifecycle Lifecycle
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	return PublishState{Lifecycle: lifecycle}, err
}

// 公開・使用不可は性能を見ない。効果の無いスペル等が使えるかは、使うもの・選ぶものを決めるときに確かめる
// （ライフサイクルの状態をほかの情報と依存させないため。2026-12-11 オーナー。core#223）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	registered, ok := state.Lifecycle.(Registered)
	if !ok {
		return nil, ErrCardNotFound
	}
	_, changed, err := registered.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		CardID:                c.CardID,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
