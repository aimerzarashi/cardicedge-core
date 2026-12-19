package presetdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type PublishCommand struct {
	PresetDeckID          ID
	PublishedByOperatorID operator.ID
}

// 公開はライフサイクルのタグだけを読む（枚数の変更と衝突させず、互いの revision も古くしない）
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.PresetDeckID)}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	return nil
}

type PublishState struct {
	Lifecycle Lifecycle
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.PresetDeckID, events)
	return PublishState{Lifecycle: lifecycle}, err
}

// 公開・使用不可はカードの構成を見ない（card.PublishCommand と同じ）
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
		PresetDeckID:          c.PresetDeckID,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
