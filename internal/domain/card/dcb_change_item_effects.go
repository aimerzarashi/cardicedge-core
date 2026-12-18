package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 変えた後の並びの全体
type ChangeItemEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

func (c ChangeItemEffectsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeItemEffectsCommand) ReferenceTags() []domain.Tag {
	return nil
}

// 効果を変えるときは、今の分類で持てるかを見るので、分類も持つ
type ChangeItemEffectsState struct {
	Lifecycle Lifecycle
	Item      bool
	Category  ItemCategory
	Effects   effect.Effects
}

func (c ChangeItemEffectsCommand) Evolve(events []domain.RecordedEvent) (ChangeItemEffectsState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeItemEffectsState{}, err
	}
	spec, item, specErr := evolveItem(c.CardID, events)
	return ChangeItemEffectsState{
		Lifecycle: lifecycle,
		Item:      item,
		Category:  spec.Category,
		Effects:   spec.Effects,
	}, specErr
}

func (c ChangeItemEffectsCommand) Decide(state ChangeItemEffectsState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if !state.Item {
		return nil, ErrNotItem
	}
	if state.Effects.Equal(c.Effects) {
		return nil, nil
	}
	if _, found := c.Effects.NotAllowed(itemAllowedEffectKinds[state.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &ItemEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Effects:             c.Effects,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
