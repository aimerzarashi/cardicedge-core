package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 使用不可にする（公開中から）。使用不可なら何も変えない。準備中からはできない
type RetireCommand struct {
	CardID              ID
	RetiredByOperatorID operator.ID
}

// 公開と同じく、ライフサイクルのタグだけを読む（性能の変更と衝突させない。core#223）
func (c RetireCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID)}
}

func (c RetireCommand) ReferenceTags() []domain.Tag {
	return nil
}

type RetireState struct {
	Lifecycle Lifecycle
}

func (c RetireCommand) Evolve(events []domain.RecordedEvent) (RetireState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	return RetireState{Lifecycle: lifecycle}, err
}

func (c RetireCommand) Decide(state RetireState, now time.Time) ([]domain.Event, error) {
	registered, ok := state.Lifecycle.(Registered)
	if !ok {
		return nil, ErrCardNotFound
	}
	_, changed, err := registered.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &RetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		RetiredByOperatorID: c.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}
