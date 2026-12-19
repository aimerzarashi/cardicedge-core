package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// 登録の直後は使用可で公開したことが無く、性能は種類ごとの既定の値
func TestEvolve_ReadsTheRegisteredCardWithDefaults(t *testing.T) {
	f := newFixture(t)
	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")
	registered := card.Registered{}

	reference, err := card.EvolvePublishReference(f.id, recordedEvents(creature...))
	require.NoError(t, err)
	require.Equal(t, master.PublishReference{Available: true}, reference)
	require.Equal(t, card.ChangeCostState{Lifecycle: registered, Cost: card.DefaultCost}, evolve(t, card.ChangeCostCommand{CardID: f.id}, item...))
	require.Equal(t, card.ChangeCreatureStatsState{Lifecycle: registered, Creature: true, Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints}, evolve(t, card.ChangeCreatureStatsCommand{CardID: f.id}, creature...))
	require.Equal(t, card.ChangeItemEffectsState{Lifecycle: registered, Item: true, Category: card.DefaultItemCategory, Effects: effect.DefaultEffects()}, evolve(t, card.ChangeItemEffectsCommand{CardID: f.id}, item...))
	require.Equal(t, card.ChangeSpellEffectState{Lifecycle: registered, Spell: true, Effect: effect.NoSpellEffect()}, evolve(t, card.ChangeSpellEffectCommand{CardID: f.id}, spell...))
	require.False(t, evolve(t, card.ChangeItemEffectsCommand{CardID: f.id}, creature...).Item)
}

// ほかのタグのイベントと一緒に読んでも、性能は性能のタグ、状態はライフサイクルのタグのイベントだけを当てる
func TestEvolve_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	history = then(history, decide(t, card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, history...))

	cost, costErr := card.ChangeCostCommand{CardID: f.id}.Evolve(recordedEvents(history...))
	lifecycle, lifecycleErr := card.EvolveLifecycle(f.id, recordedEvents(history...))

	require.NoError(t, costErr)
	require.NoError(t, lifecycleErr)
	require.Equal(t, cardtest.Cost(t, 30), cost.Cost)
	require.Equal(t, card.Registered{}, lifecycle)
}

// 登録されていないカードは、Evolve では未登録として読み、Decide が見つからないとする
func TestDecide_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)
	name := cardtest.Name(t, "剣")

	unregistered := card.Unregistered{}

	_, cost := card.ChangeCostCommand{CardID: f.id}.Decide(card.ChangeCostState{Lifecycle: unregistered}, changedAt)
	_, elements := card.ChangeCreatureElementsCommand{CardID: f.id}.Decide(card.ChangeCreatureElementsState{Lifecycle: unregistered}, changedAt)
	_, rename := card.RenameCommand{CardID: f.id, Name: name}.Decide(card.RenameState{Lifecycle: unregistered}, changedAt)

	require.ErrorIs(t, cost, card.ErrCardNotFound)
	require.ErrorIs(t, elements, card.ErrCardNotFound)
	require.ErrorIs(t, rename, card.ErrCardNotFound)
	require.Equal(t, card.Unregistered{}, evolve(t, card.PublishCommand{CardID: f.id}).Lifecycle)
}
