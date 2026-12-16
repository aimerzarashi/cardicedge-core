package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeItemEffectsBoundary(cardID ID) domain.Boundary[CardChangeItemEffectsState] {
	return specBoundary(cardID, EvolveCardChangeItemEffects)
}

// 変えた後の並びの全体
type CardChangeItemEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

// 効果を変えるときは、今の分類で持てるかを見るので、分類も持つ
type CardChangeItemEffectsState struct {
	Item     bool
	Category ItemCategory
	Effects  effect.Effects
}

func EvolveCardChangeItemEffects(cardID ID, events []domain.RecordedEvent) (CardChangeItemEffectsState, error) {
	spec, item, err := existingItem(cardID, events)
	return CardChangeItemEffectsState{Item: item, Category: spec.Category, Effects: spec.Effects}, err
}

func DecideCardChangeItemEffects(
	state CardChangeItemEffectsState, cmd CardChangeItemEffectsCommand, now time.Time,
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
	event := &CardItemEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effects:             cmd.Effects,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
