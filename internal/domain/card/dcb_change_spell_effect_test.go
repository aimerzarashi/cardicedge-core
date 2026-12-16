package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// 効果のあるスペルを効果なしに戻せる（性能の判断はライフサイクルの状態によらない。core#223）
func TestDecideCardChangeSpellEffect_RemovesTheEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")
	history = then(history, decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 1)}, history...))

	events := decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: effect.NoSpellEffect()}, history...)

	require.Len(t, events, 1)
	require.True(t, evolve(t, card.CardChangeSpellEffectBoundary(f.id), then(history, events)...).Effect.Equal(effect.NoSpellEffect()))
}

func TestDecideCardChangeSpellEffect_EmitsEventAndMakesTheEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")

	events := decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID}, history...)

	require.Equal(t, []domain.Event{&card.CardSpellEffectChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID,
	}}, events)
	require.True(t, evolve(t, card.CardChangeSpellEffectBoundary(f.id), then(history, events)...).Effect.Equal(drawCards(t, 2)))
}
