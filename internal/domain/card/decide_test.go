package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
)

func TestDecideCardRegister_EmitsRegisteredEventWithDefaultsAndTheName(t *testing.T) {
	f := newFixture(t)

	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")

	require.Equal(t, []domain.Event{
		&card.CardCreatureRegisteredEvent{
			EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
			Cost: card.DefaultCost, Rarity: card.DefaultRarity,
			Elements: card.DefaultCreatureElements(), Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints,
			ItemRestrictions: card.DefaultItemRestrictions(), PlacementRestrictions: card.DefaultPlacementRestrictions(), Effects: effect.DefaultEffects(),
			RegisteredByOperatorID: f.operatorID,
		},
		&card.CardNameRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), Name: cardtest.Name(t, "ドラゴン"), CardID: f.id},
	}, creature)
	require.Equal(t, &card.CardItemRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Category: card.DefaultItemCategory, Effects: effect.DefaultEffects(),
		RegisteredByOperatorID: f.operatorID,
	}, item[0])
	require.Equal(t, &card.CardSpellRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Effect: effect.NoSpellEffect(),
		RegisteredByOperatorID: f.operatorID,
	}, spell[0])
}

// 発行した ID のカードがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideCardRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	history := f.registerCreature(t, "ドラゴン")
	name := cardtest.Name(t, "剣")

	_, creature := card.DecideCardRegisterCreature(evolve(t, card.CardRegisterCreatureBoundary(f.id, name), history...), card.CardRegisterCreatureCommand{CardID: f.id, Name: name}, changedAt)
	_, item := card.DecideCardRegisterItem(evolve(t, card.CardRegisterItemBoundary(f.id, name), history...), card.CardRegisterItemCommand{CardID: f.id, Name: name}, changedAt)
	_, spell := card.DecideCardRegisterSpell(evolve(t, card.CardRegisterSpellBoundary(f.id, name), history...), card.CardRegisterSpellCommand{CardID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, creature, card.ErrInvalidCardState)
	require.ErrorIs(t, item, card.ErrInvalidCardState)
	require.ErrorIs(t, spell, card.ErrInvalidCardState)
}

// 変わらない操作は、イベントを作らない（版を進めず、画面の revision を古くしないため）
func TestDecideCardStatus_EmitsNothingWhenStatusIsUnchanged(t *testing.T) {
	f := newFixture(t)

	published := f.publish(t, f.published(t)...)
	retired := f.retire(t, f.retired(t)...)

	require.Empty(t, published)
	require.Empty(t, retired)
}

func TestDecideCardChange_CostAndRarityOfEveryKind(t *testing.T) {
	f := newFixture(t)

	for _, registered := range [][]domain.Event{f.registerCreature(t, "ドラゴン"), f.registerItem(t, "剣"), f.registerSpell(t, "雷")} {
		costEvents := decide(t, card.CardChangeCostBoundary(f.id), card.DecideCardChangeCost, card.CardChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID}, registered...)
		history := then(registered, costEvents)
		rarityEvents := decide(t, card.CardChangeRarityBoundary(f.id), card.DecideCardChangeRarity, card.CardChangeRarityCommand{CardID: f.id, Rarity: card.RarityRare, ChangedByOperatorID: f.operatorID}, history...)
		history = then(history, rarityEvents)

		require.Equal(t, []domain.Event{&card.CardCostChangedEvent{
			EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID,
		}}, costEvents)
		require.Equal(t, []domain.Event{&card.CardRarityChangedEvent{
			EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Rarity: card.RarityRare, ChangedByOperatorID: f.operatorID,
		}}, rarityEvents)
		require.Equal(t, cardtest.Cost(t, 30), evolve(t, card.CardChangeCostBoundary(f.id), history...).Cost)
		require.Equal(t, card.RarityRare, evolve(t, card.CardChangeRarityBoundary(f.id), history...).Rarity)
	}
}

func TestDecideCardChange_CreatureSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registerCreature(t, "ドラゴン")
	effects := effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 70), effecttest.NullifyReceivedDamage(t, "fire"), effect.NewForbidInvasionEffect())

	history = then(history, decide(t, card.CardChangeCreatureElementsBoundary(f.id), card.DecideCardChangeCreatureElements, card.CardChangeCreatureElementsCommand{CardID: f.id, Elements: cardtest.CreatureElements(t, "water", "fire")}, history...))
	history = then(history, decide(t, card.CardChangeCreatureStatsBoundary(f.id), card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 0), HitPoints: cardtest.HitPoints(t, 60)}, history...))
	history = then(history, decide(t, card.CardChangeCreatureItemRestrictionsBoundary(f.id), card.DecideCardChangeCreatureItemRestrictions, card.CardChangeCreatureItemRestrictionsCommand{CardID: f.id, ItemRestrictions: cardtest.ItemRestrictions(t, "scroll")}, history...))
	history = then(history, decide(t, card.CardChangeCreaturePlacementRestrictionsBoundary(f.id), card.DecideCardChangeCreaturePlacementRestrictions, card.CardChangeCreaturePlacementRestrictionsCommand{CardID: f.id, PlacementRestrictions: cardtest.PlacementRestrictions(t, "water")}, history...))
	history = then(history, decide(t, card.CardChangeCreatureEffectsBoundary(f.id), card.DecideCardChangeCreatureEffects, card.CardChangeCreatureEffectsCommand{CardID: f.id, Effects: effects}, history...))

	require.Equal(t, cardtest.CreatureElements(t, "fire", "water"), evolve(t, card.CardChangeCreatureElementsBoundary(f.id), history...).Elements)
	require.Equal(t, card.CardChangeCreatureStatsState{Creature: true, Attack: cardtest.Attack(t, 0), HitPoints: cardtest.HitPoints(t, 60)}, evolve(t, card.CardChangeCreatureStatsBoundary(f.id), history...))
	require.Equal(t, cardtest.ItemRestrictions(t, "scroll"), evolve(t, card.CardChangeCreatureItemRestrictionsBoundary(f.id), history...).ItemRestrictions)
	require.Equal(t, cardtest.PlacementRestrictions(t, "water"), evolve(t, card.CardChangeCreaturePlacementRestrictionsBoundary(f.id), history...).PlacementRestrictions)
	require.Equal(t, effects, evolve(t, card.CardChangeCreatureEffectsBoundary(f.id), history...).Effects)
}

// 同じ値への変更は、イベントを作らない（版を進めず、画面の revision を古くしないため）
func TestDecideCardChange_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")

	results := [][]domain.Event{
		decide(t, card.CardChangeCostBoundary(f.id), card.DecideCardChangeCost, card.CardChangeCostCommand{CardID: f.id, Cost: card.DefaultCost}, creature...),
		decide(t, card.CardChangeRarityBoundary(f.id), card.DecideCardChangeRarity, card.CardChangeRarityCommand{CardID: f.id, Rarity: card.DefaultRarity}, item...),
		decide(t, card.CardChangeCreatureElementsBoundary(f.id), card.DecideCardChangeCreatureElements, card.CardChangeCreatureElementsCommand{CardID: f.id, Elements: card.DefaultCreatureElements()}, creature...),
		decide(t, card.CardChangeCreatureStatsBoundary(f.id), card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{CardID: f.id, Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints}, creature...),
		decide(t, card.CardChangeCreatureItemRestrictionsBoundary(f.id), card.DecideCardChangeCreatureItemRestrictions, card.CardChangeCreatureItemRestrictionsCommand{CardID: f.id, ItemRestrictions: card.DefaultItemRestrictions()}, creature...),
		decide(t, card.CardChangeCreaturePlacementRestrictionsBoundary(f.id), card.DecideCardChangeCreaturePlacementRestrictions, card.CardChangeCreaturePlacementRestrictionsCommand{CardID: f.id, PlacementRestrictions: card.DefaultPlacementRestrictions()}, creature...),
		decide(t, card.CardChangeCreatureEffectsBoundary(f.id), card.DecideCardChangeCreatureEffects, card.CardChangeCreatureEffectsCommand{CardID: f.id, Effects: effect.DefaultEffects()}, creature...),
		decide(t, card.CardChangeItemCategoryBoundary(f.id), card.DecideCardChangeItemCategory, card.CardChangeItemCategoryCommand{CardID: f.id, Category: card.DefaultItemCategory}, item...),
		decide(t, card.CardChangeItemEffectsBoundary(f.id), card.DecideCardChangeItemEffects, card.CardChangeItemEffectsCommand{CardID: f.id, Effects: effect.DefaultEffects()}, item...),
		decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: effect.NoSpellEffect()}, spell...),
	}

	for _, events := range results {
		require.Empty(t, events)
	}
}

// 種類だけの操作を違う種類のカードにすると、種類の誤りにする（application 層が見つからない扱いにするため）
func TestDecideCardChange_RejectsOtherKind(t *testing.T) {
	f := newFixture(t)
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")
	creature := f.registerCreature(t, "ドラゴン")

	_, notCreature := card.DecideCardChangeCreatureStats(evolve(t, card.CardChangeCreatureStatsBoundary(f.id), item...), card.CardChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50)}, changedAt)
	_, notItem := card.DecideCardChangeItemCategory(evolve(t, card.CardChangeItemCategoryBoundary(f.id), spell...), card.CardChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryArmor}, changedAt)
	_, notSpell := card.DecideCardChangeSpellEffect(evolve(t, card.CardChangeSpellEffectBoundary(f.id), creature...), card.CardChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 1)}, changedAt)

	require.ErrorIs(t, notCreature, card.ErrNotCreature)
	require.ErrorIs(t, notItem, card.ErrNotItem)
	require.ErrorIs(t, notSpell, card.ErrNotSpell)
}

func TestDecideCardChange_ItemSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registerItem(t, "剣")
	effects := effecttest.Effects(t, effecttest.HitPointsModifier(20))

	history = then(history, decide(t, card.CardChangeItemCategoryBoundary(f.id), card.DecideCardChangeItemCategory, card.CardChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryArmor}, history...))
	history = then(history, decide(t, card.CardChangeItemEffectsBoundary(f.id), card.DecideCardChangeItemEffects, card.CardChangeItemEffectsCommand{CardID: f.id, Effects: effects}, history...))

	require.Equal(t, card.CardChangeItemEffectsState{Item: true, Category: card.ItemCategoryArmor, Effects: effects}, evolve(t, card.CardChangeItemEffectsBoundary(f.id), history...))
}

// 分類で持てない効果に変える・今の効果を持てない分類に変えるのは、どちらも止める
func TestDecideCardChange_RejectsItemEffectsNotAllowedInTheCategory(t *testing.T) {
	f := newFixture(t)
	registered := f.registerItem(t, "剣")
	weapon := then(registered, decide(t, card.CardChangeItemEffectsBoundary(f.id), card.DecideCardChangeItemEffects, card.CardChangeItemEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effecttest.AttackModifier(10))}, registered...))

	_, effectsErr := card.DecideCardChangeItemEffects(evolve(t, card.CardChangeItemEffectsBoundary(f.id), registered...), card.CardChangeItemEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effecttest.HitPointsModifier(10))}, changedAt)
	_, categoryErr := card.DecideCardChangeItemCategory(evolve(t, card.CardChangeItemCategoryBoundary(f.id), weapon...), card.CardChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryArmor}, changedAt)

	require.ErrorIs(t, effectsErr, card.ErrItemEffectNotAllowed)
	require.ErrorIs(t, categoryErr, card.ErrItemEffectNotAllowed)
}
