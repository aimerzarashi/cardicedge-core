package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// 効果のあるスペルを効果なしに戻せる（性能の判断はライフサイクルの状態によらない。core#223）
func TestDecideChangeSpellEffect_RemovesTheEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")
	history = then(history, decide(t, card.ChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 1)}, history...))
	command := card.ChangeSpellEffectCommand{CardID: f.id, Effect: effect.NoSpellEffect()}

	events := decide(t, command, history...)

	require.Len(t, events, 1)
	require.True(t, evolve(t, command, then(history, events)...).Effect.Equal(effect.NoSpellEffect()))
}

func TestDecideChangeSpellEffect_EmitsEventAndMakesTheEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")
	command := card.ChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID}

	events := decide(t, command, history...)

	require.Equal(t, []domain.Event{&card.SpellEffectChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID,
	}}, events)
	require.True(t, evolve(t, command, then(history, events)...).Effect.Equal(drawCards(t, 2)))
}
