package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type ChangeItemCategoryCommand struct {
	CardID              ID
	Category            ItemCategory
	ChangedByOperatorID operator.ID
}

func (c ChangeItemCategoryCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeItemCategoryCommand) ReferenceTags() []domain.Tag {
	return nil
}

// 分類を変えるときは、今の効果を新しい分類で持てるかを見るので、効果も持つ
type ChangeItemCategoryState struct {
	Lifecycle Lifecycle
	Item      bool
	Category  ItemCategory
	Effects   effect.Effects
}

func (c ChangeItemCategoryCommand) Evolve(events []domain.RecordedEvent) (ChangeItemCategoryState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeItemCategoryState{}, err
	}
	spec, item, specErr := evolveItem(c.CardID, events)
	return ChangeItemCategoryState{
		Lifecycle: lifecycle,
		Item:      item,
		Category:  spec.Category,
		Effects:   spec.Effects,
	}, specErr
}

// 今の効果を持てない分類には変えられない
func (c ChangeItemCategoryCommand) Decide(state ChangeItemCategoryState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if !state.Item {
		return nil, ErrNotItem
	}
	if state.Category == c.Category {
		return nil, nil
	}
	if _, found := state.Effects.NotAllowed(itemAllowedEffectKinds[c.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &ItemCategoryChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Category:            c.Category,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
