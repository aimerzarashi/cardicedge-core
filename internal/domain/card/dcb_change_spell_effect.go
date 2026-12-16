package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeSpellEffectBoundary(cardID ID) domain.Boundary[CardChangeSpellEffectState] {
	return specBoundary(cardID, EvolveCardChangeSpellEffect)
}

// 変えた後の効果の全体（効果なしも含む）
type CardChangeSpellEffectCommand struct {
	CardID              ID
	Effect              effect.SpellEffect
	ChangedByOperatorID operator.ID
}

type CardChangeSpellEffectState struct {
	Spell  bool
	Effect effect.SpellEffect
}

func EvolveCardChangeSpellEffect(cardID ID, events []domain.RecordedEvent) (CardChangeSpellEffectState, error) {
	current, err := existingSpec(cardID, events)
	if err != nil {
		return CardChangeSpellEffectState{}, err
	}
	spec, spell := current.spec.(SpellSpec)
	return CardChangeSpellEffectState{Spell: spell, Effect: spec.Effect}, nil
}

func DecideCardChangeSpellEffect(
	state CardChangeSpellEffectState, cmd CardChangeSpellEffectCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Spell {
		return nil, ErrNotSpell
	}
	if state.Effect.Equal(cmd.Effect) {
		return nil, nil
	}
	event := &CardSpellEffectChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effect:              cmd.Effect,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
