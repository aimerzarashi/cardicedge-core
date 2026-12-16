package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeItemEffectsBoundary(cardID ID) domain.Boundary[ChangeItemEffectsState] {
	return specBoundary(cardID, EvolveChangeItemEffects)
}

// 変えた後の並びの全体
type ChangeItemEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

// 効果を変えるときは、今の分類で持てるかを見るので、分類も持つ
type ChangeItemEffectsState struct {
	Item     bool
	Category ItemCategory
	Effects  effect.Effects
}

func EvolveChangeItemEffects(cardID ID, events []domain.RecordedEvent) (ChangeItemEffectsState, error) {
	spec, item, err := existingItem(cardID, events)
	return ChangeItemEffectsState{Item: item, Category: spec.Category, Effects: spec.Effects}, err
}

func DecideChangeItemEffects(
	state ChangeItemEffectsState, cmd ChangeItemEffectsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Item {
		return nil, ErrNotItem
	}
	if state.Effects.Equal(cmd.Effects) {
		return nil, nil
	}
	if _, found := cmd.Effects.NotAllowed(itemAllowedEffectKinds[state.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &ItemEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effects:             cmd.Effects,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
