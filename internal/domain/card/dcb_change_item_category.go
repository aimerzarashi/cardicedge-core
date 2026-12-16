package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeItemCategoryBoundary(cardID ID) domain.Boundary[CardChangeItemCategoryState] {
	return specBoundary(cardID, EvolveCardChangeItemCategory)
}

type CardChangeItemCategoryCommand struct {
	CardID              ID
	Category            ItemCategory
	ChangedByOperatorID operator.ID
}

// 分類を変えるときは、今の効果を新しい分類で持てるかを見るので、効果も持つ
type CardChangeItemCategoryState struct {
	Item     bool
	Category ItemCategory
	Effects  effect.Effects
}

func EvolveCardChangeItemCategory(cardID ID, events []domain.RecordedEvent) (CardChangeItemCategoryState, error) {
	spec, item, err := existingItem(cardID, events)
	return CardChangeItemCategoryState{Item: item, Category: spec.Category, Effects: spec.Effects}, err
}

// 今の効果を持てない分類には変えられない
func DecideCardChangeItemCategory(
	state CardChangeItemCategoryState, cmd CardChangeItemCategoryCommand, now time.Time,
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
	event := &CardItemCategoryChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Category:            cmd.Category,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
