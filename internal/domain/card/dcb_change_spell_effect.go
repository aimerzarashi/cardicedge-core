package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 変えた後の効果の全体（効果なしも含む）
type ChangeSpellEffectCommand struct {
	CardID              ID
	Effect              effect.SpellEffect
	ChangedByOperatorID operator.ID
}

func (c ChangeSpellEffectCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeSpellEffectCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeSpellEffectState struct {
	Lifecycle Lifecycle
	Spell     bool
	Effect    effect.SpellEffect
}

func (c ChangeSpellEffectCommand) Evolve(events []domain.RecordedEvent) (ChangeSpellEffectState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeSpellEffectState{}, err
	}
	spec, spell, specErr := evolveSpell(c.CardID, events)
	return ChangeSpellEffectState{Lifecycle: lifecycle, Spell: spell, Effect: spec.Effect}, specErr
}

func (c ChangeSpellEffectCommand) Decide(state ChangeSpellEffectState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if !state.Spell {
		return nil, ErrNotSpell
	}
	if state.Effect.Equal(c.Effect) {
		return nil, nil
	}
	event := &SpellEffectChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Effect:              c.Effect,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
