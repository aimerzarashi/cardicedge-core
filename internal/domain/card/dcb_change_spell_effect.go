package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeSpellEffectBoundary(cardID ID) domain.Boundary[ChangeSpellEffectState] {
	return specBoundary(cardID, EvolveChangeSpellEffect)
}

// 変えた後の効果の全体（効果なしも含む）
type ChangeSpellEffectCommand struct {
	CardID              ID
	Effect              effect.SpellEffect
	ChangedByOperatorID operator.ID
}

type ChangeSpellEffectState struct {
	Spell  bool
	Effect effect.SpellEffect
}

func EvolveChangeSpellEffect(cardID ID, events []domain.RecordedEvent) (ChangeSpellEffectState, error) {
	current, err := existingSpec(cardID, events)
	if err != nil {
		return ChangeSpellEffectState{}, err
	}
	spec, spell := current.spec.(SpellSpec)
	return ChangeSpellEffectState{Spell: spell, Effect: spec.Effect}, nil
}

func DecideChangeSpellEffect(
	state ChangeSpellEffectState, cmd ChangeSpellEffectCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Spell {
		return nil, ErrNotSpell
	}
	if state.Effect.Equal(cmd.Effect) {
		return nil, nil
	}
	event := &SpellEffectChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effect:              cmd.Effect,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
