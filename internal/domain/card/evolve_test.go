package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// 登録の直後は準備中で、性能は種類ごとの既定の値
func TestEvolveCard_ReadsTheRegisteredCardAsDraftWithDefaults(t *testing.T) {
	f := newFixture(t)
	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")

	require.Equal(t, card.StatusDraft, f.status(t, creature...))
	require.Equal(t, card.CardChangeCostState{Cost: card.DefaultCost}, evolve(t, card.CardChangeCostBoundary(f.id), item...))
	require.Equal(t, card.CardChangeCreatureStatsState{Creature: true, Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints}, evolve(t, card.CardChangeCreatureStatsBoundary(f.id), creature...))
	require.Equal(t, card.CardChangeItemEffectsState{Item: true, Category: card.DefaultItemCategory, Effects: effect.DefaultEffects()}, evolve(t, card.CardChangeItemEffectsBoundary(f.id), item...))
	require.Equal(t, card.CardChangeSpellEffectState{Spell: true, Effect: effect.NoSpellEffect()}, evolve(t, card.CardChangeSpellEffectBoundary(f.id), spell...))
	require.False(t, evolve(t, card.CardChangeItemEffectsBoundary(f.id), creature...).Item)
}

// 登録が 2 回ある記録は壊れているので、読めない
func TestEvolveCard_RejectsRegisteredEventWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	registered := f.registerCreature(t, "ドラゴン")
	history := then(registered, registered)

	_, spec := card.CardChangeCostBoundary(f.id).Evolve(recordedEvents(history...))
	_, lifecycle := card.CardPublishBoundary(f.id).Evolve(recordedEvents(history...))

	require.ErrorIs(t, spec, card.ErrInvalidCardState)
	require.ErrorIs(t, lifecycle, card.ErrInvalidCardState)
}

// ほかのタグのイベントと一緒に読んでも、性能は性能のタグ、状態はライフサイクルのタグのイベントだけを当てる
func TestEvolveCard_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	history = then(history, decide(t, card.CardChangeCostBoundary(f.id), card.DecideCardChangeCost, card.CardChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, history...))

	cost, costErr := card.EvolveCardChangeCost(f.id, recordedEvents(history...))
	status, statusErr := card.EvolveCardPublish(f.id, recordedEvents(history...))

	require.NoError(t, costErr)
	require.NoError(t, statusErr)
	require.Equal(t, cardtest.Cost(t, 30), cost.Cost)
	require.Equal(t, card.StatusPublished, status.Status)
}

func TestEvolveCard_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)

	_, publish := card.CardPublishBoundary(f.id).Evolve(nil)
	_, retire := card.CardRetireBoundary(f.id).Evolve(nil)
	_, cost := card.CardChangeCostBoundary(f.id).Evolve(nil)
	_, elements := card.CardChangeCreatureElementsBoundary(f.id).Evolve(nil)
	_, rename := card.CardRenameBoundary(f.id, cardtest.Name(t, "剣")).Evolve(nil)

	require.ErrorIs(t, publish, card.ErrCardNotFound)
	require.ErrorIs(t, retire, card.ErrCardNotFound)
	require.ErrorIs(t, cost, card.ErrCardNotFound)
	require.ErrorIs(t, elements, card.ErrCardNotFound)
	require.ErrorIs(t, rename, card.ErrCardNotFound)
}
