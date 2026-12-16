package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeItemCategoryBoundary(cardID ID) domain.Boundary[ChangeItemCategoryState] {
	return specBoundary(cardID, EvolveChangeItemCategory)
}

type ChangeItemCategoryCommand struct {
	CardID              ID
	Category            ItemCategory
	ChangedByOperatorID operator.ID
}

// 分類を変えるときは、今の効果を新しい分類で持てるかを見るので、効果も持つ
type ChangeItemCategoryState struct {
	Item     bool
	Category ItemCategory
	Effects  effect.Effects
}

func EvolveChangeItemCategory(cardID ID, events []domain.RecordedEvent) (ChangeItemCategoryState, error) {
	spec, item, err := existingItem(cardID, events)
	return ChangeItemCategoryState{Item: item, Category: spec.Category, Effects: spec.Effects}, err
}

// 今の効果を持てない分類には変えられない
func DecideChangeItemCategory(
	state ChangeItemCategoryState, cmd ChangeItemCategoryCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Item {
		return nil, ErrNotItem
	}
	if state.Category == cmd.Category {
		return nil, nil
	}
	if _, found := state.Effects.NotAllowed(itemAllowedEffectKinds[cmd.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &ItemCategoryChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Category:            cmd.Category,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
