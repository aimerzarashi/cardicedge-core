package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// 登録の直後は準備中で、性能は種類ごとの既定の値
func TestEvolve_ReadsTheRegisteredCardAsDraftWithDefaults(t *testing.T) {
	f := newFixture(t)
	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")

	require.Equal(t, card.StatusDraft, f.status(t, creature...))
	require.Equal(t, card.ChangeCostState{Cost: card.DefaultCost}, evolve(t, card.ChangeCostBoundary(f.id), item...))
	require.Equal(t, card.ChangeCreatureStatsState{Creature: true, Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints}, evolve(t, card.ChangeCreatureStatsBoundary(f.id), creature...))
	require.Equal(t, card.ChangeItemEffectsState{Item: true, Category: card.DefaultItemCategory, Effects: effect.DefaultEffects()}, evolve(t, card.ChangeItemEffectsBoundary(f.id), item...))
	require.Equal(t, card.ChangeSpellEffectState{Spell: true, Effect: effect.NoSpellEffect()}, evolve(t, card.ChangeSpellEffectBoundary(f.id), spell...))
	require.False(t, evolve(t, card.ChangeItemEffectsBoundary(f.id), creature...).Item)
}

// 登録が 2 回ある記録は壊れているので、読めない
func TestEvolve_RejectsRegisteredEventWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	registered := f.registerCreature(t, "ドラゴン")
	history := then(registered, registered)

	_, spec := card.ChangeCostBoundary(f.id).Evolve(recordedEvents(history...))
	_, lifecycle := card.PublishBoundary(f.id).Evolve(recordedEvents(history...))

	require.ErrorIs(t, spec, card.ErrInvalidCardState)
	require.ErrorIs(t, lifecycle, card.ErrInvalidCardState)
}

// ほかのタグのイベントと一緒に読んでも、性能は性能のタグ、状態はライフサイクルのタグのイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	history = then(history, decide(t, card.ChangeCostBoundary(f.id), card.DecideChangeCost, card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, history...))

	cost, costErr := card.EvolveChangeCost(f.id, recordedEvents(history...))
	status, statusErr := card.EvolvePublish(f.id, recordedEvents(history...))

	require.NoError(t, costErr)
	require.NoError(t, statusErr)
	require.Equal(t, cardtest.Cost(t, 30), cost.Cost)
	require.Equal(t, card.StatusPublished, status.Status)
}

func TestEvolve_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)

	_, publish := card.PublishBoundary(f.id).Evolve(nil)
	_, retire := card.RetireBoundary(f.id).Evolve(nil)
	_, cost := card.ChangeCostBoundary(f.id).Evolve(nil)
	_, elements := card.ChangeCreatureElementsBoundary(f.id).Evolve(nil)
	_, rename := card.RenameBoundary(f.id, cardtest.Name(t, "剣")).Evolve(nil)

	require.ErrorIs(t, publish, card.ErrCardNotFound)
	require.ErrorIs(t, retire, card.ErrCardNotFound)
	require.ErrorIs(t, cost, card.ErrCardNotFound)
	require.ErrorIs(t, elements, card.ErrCardNotFound)
	require.ErrorIs(t, rename, card.ErrCardNotFound)
}
