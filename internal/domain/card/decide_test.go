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

func TestDecideRegister_EmitsRegisteredEventWithDefaultsAndTheName(t *testing.T) {
	f := newFixture(t)

	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")

	require.Equal(t, []domain.Event{
		&card.CreatureRegisteredEvent{
			EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
			Cost: card.DefaultCost, Rarity: card.DefaultRarity,
			Elements: card.DefaultCreatureElements(), Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints,
			ItemRestrictions: card.DefaultItemRestrictions(), PlacementRestrictions: card.DefaultPlacementRestrictions(), Effects: effect.DefaultEffects(),
			RegisteredByOperatorID: f.operatorID,
		},
		&card.NameRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), Name: cardtest.Name(t, "ドラゴン"), CardID: f.id},
	}, creature)
	require.Equal(t, &card.ItemRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Category: card.DefaultItemCategory, Effects: effect.DefaultEffects(),
		RegisteredByOperatorID: f.operatorID,
	}, item[0])
	require.Equal(t, &card.SpellRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Effect: effect.NoSpellEffect(),
		RegisteredByOperatorID: f.operatorID,
	}, spell[0])
}

// 発行した ID のカードがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	history := f.registerCreature(t, "ドラゴン")
	name := cardtest.Name(t, "剣")
	creatureCommand := card.RegisterCreatureCommand{CardID: f.id, Name: name}
	itemCommand := card.RegisterItemCommand{CardID: f.id, Name: name}
	spellCommand := card.RegisterSpellCommand{CardID: f.id, Name: name}

	_, creature := creatureCommand.Decide(evolve(t, creatureCommand, history...), changedAt)
	_, item := itemCommand.Decide(evolve(t, itemCommand, history...), changedAt)
	_, spell := spellCommand.Decide(evolve(t, spellCommand, history...), changedAt)

	require.ErrorIs(t, creature, card.ErrInvalidCardState)
	require.ErrorIs(t, item, card.ErrInvalidCardState)
	require.ErrorIs(t, spell, card.ErrInvalidCardState)
}

// 変わらない操作は、イベントを作らない（版を進めず、画面の revision を古くしないため）
func TestDecideStatus_EmitsNothingWhenStatusIsUnchanged(t *testing.T) {
	f := newFixture(t)

	published := f.publish(t, f.published(t)...)
	retired := f.retire(t, f.retired(t)...)

	require.Empty(t, published)
	require.Empty(t, retired)
}

func TestDecideChange_CostAndRarityOfEveryKind(t *testing.T) {
	f := newFixture(t)
	costCommand := card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID}
	rarityCommand := card.ChangeRarityCommand{CardID: f.id, Rarity: card.RarityRare, ChangedByOperatorID: f.operatorID}

	for _, registered := range [][]domain.Event{f.registerCreature(t, "ドラゴン"), f.registerItem(t, "剣"), f.registerSpell(t, "雷")} {
		costEvents := decide(t, costCommand, registered...)
		history := then(registered, costEvents)
		rarityEvents := decide(t, rarityCommand, history...)
		history = then(history, rarityEvents)

		require.Equal(t, []domain.Event{&card.CostChangedEvent{
			EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID,
		}}, costEvents)
		require.Equal(t, []domain.Event{&card.RarityChangedEvent{
			EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Rarity: card.RarityRare, ChangedByOperatorID: f.operatorID,
		}}, rarityEvents)
		require.Equal(t, cardtest.Cost(t, 30), evolve(t, costCommand, history...).Cost)
		require.Equal(t, card.RarityRare, evolve(t, rarityCommand, history...).Rarity)
	}
}

func TestDecideChange_CreatureSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registerCreature(t, "ドラゴン")
	effects := effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 70), effecttest.NullifyReceivedDamage(t, "fire"), effect.NewForbidInvasionEffect())
	elementsCommand := card.ChangeCreatureElementsCommand{CardID: f.id, Elements: cardtest.CreatureElements(t, "water", "fire")}
	statsCommand := card.ChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 0), HitPoints: cardtest.HitPoints(t, 60)}
	restrictionsCommand := card.ChangeCreatureRestrictionsCommand{
		CardID:                f.id,
		ItemRestrictions:      cardtest.ItemRestrictions(t, "scroll"),
		PlacementRestrictions: cardtest.PlacementRestrictions(t, "water"),
	}
	effectsCommand := card.ChangeCreatureEffectsCommand{CardID: f.id, Effects: effects}

	history = then(history, decide(t, elementsCommand, history...))
	history = then(history, decide(t, statsCommand, history...))
	history = then(history, decide(t, restrictionsCommand, history...))
	history = then(history, decide(t, effectsCommand, history...))

	require.Equal(t, cardtest.CreatureElements(t, "fire", "water"), evolve(t, elementsCommand, history...).Elements)
	draft := card.Registered{Status: card.StatusDraft}
	require.Equal(t, card.ChangeCreatureStatsState{Lifecycle: draft, Creature: true, Attack: cardtest.Attack(t, 0), HitPoints: cardtest.HitPoints(t, 60)}, evolve(t, statsCommand, history...))
	restrictions := evolve(t, restrictionsCommand, history...)
	require.Equal(t, cardtest.ItemRestrictions(t, "scroll"), restrictions.ItemRestrictions)
	require.Equal(t, cardtest.PlacementRestrictions(t, "water"), restrictions.PlacementRestrictions)
	require.Equal(t, effects, evolve(t, effectsCommand, history...).Effects)
}

// 同じ値への変更は、イベントを作らない（版を進めず、画面の revision を古くしないため）
func TestDecideChange_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")

	results := [][]domain.Event{
		decide(t, card.ChangeCostCommand{CardID: f.id, Cost: card.DefaultCost}, creature...),
		decide(t, card.ChangeRarityCommand{CardID: f.id, Rarity: card.DefaultRarity}, item...),
		decide(t, card.ChangeCreatureElementsCommand{CardID: f.id, Elements: card.DefaultCreatureElements()}, creature...),
		decide(t, card.ChangeCreatureStatsCommand{CardID: f.id, Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints}, creature...),
		decide(t, card.ChangeCreatureRestrictionsCommand{
			CardID:                f.id,
			ItemRestrictions:      card.DefaultItemRestrictions(),
			PlacementRestrictions: card.DefaultPlacementRestrictions(),
		}, creature...),
		decide(t, card.ChangeCreatureEffectsCommand{CardID: f.id, Effects: effect.DefaultEffects()}, creature...),
		decide(t, card.ChangeItemCategoryCommand{CardID: f.id, Category: card.DefaultItemCategory}, item...),
		decide(t, card.ChangeItemEffectsCommand{CardID: f.id, Effects: effect.DefaultEffects()}, item...),
		decide(t, card.ChangeSpellEffectCommand{CardID: f.id, Effect: effect.NoSpellEffect()}, spell...),
	}

	for _, events := range results {
		require.Empty(t, events)
	}
}

// 種類だけの操作を違う種類のカードにすると、種類の誤りにする（application 層が見つからない扱いにするため）
func TestDecideChange_RejectsOtherKind(t *testing.T) {
	f := newFixture(t)
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")
	creature := f.registerCreature(t, "ドラゴン")
	statsCommand := card.ChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50)}
	categoryCommand := card.ChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryArmor}
	spellEffectCommand := card.ChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 1)}

	_, notCreature := statsCommand.Decide(evolve(t, statsCommand, item...), changedAt)
	_, notItem := categoryCommand.Decide(evolve(t, categoryCommand, spell...), changedAt)
	_, notSpell := spellEffectCommand.Decide(evolve(t, spellEffectCommand, creature...), changedAt)

	require.ErrorIs(t, notCreature, card.ErrNotCreature)
	require.ErrorIs(t, notItem, card.ErrNotItem)
	require.ErrorIs(t, notSpell, card.ErrNotSpell)
}

// 登録されていないカードへの変更は、見つからない（状態は Evolve が未登録として読む）
func TestDecideChange_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)
	costCommand := card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}
	statsCommand := card.ChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50)}

	_, cost := costCommand.Decide(evolve(t, costCommand), changedAt)
	_, stats := statsCommand.Decide(evolve(t, statsCommand), changedAt)

	require.ErrorIs(t, cost, card.ErrCardNotFound)
	require.ErrorIs(t, stats, card.ErrCardNotFound)
}

func TestDecideChange_ItemSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registerItem(t, "剣")
	effects := effecttest.Effects(t, effecttest.HitPointsModifier(20))
	categoryCommand := card.ChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryArmor}
	effectsCommand := card.ChangeItemEffectsCommand{CardID: f.id, Effects: effects}

	history = then(history, decide(t, categoryCommand, history...))
	history = then(history, decide(t, effectsCommand, history...))

	draft := card.Registered{Status: card.StatusDraft}
	require.Equal(t, card.ChangeItemEffectsState{Lifecycle: draft, Item: true, Category: card.ItemCategoryArmor, Effects: effects}, evolve(t, effectsCommand, history...))
}

// 分類で持てない効果に変える・今の効果を持てない分類に変えるのは、どちらも止める
func TestDecideChange_RejectsItemEffectsNotAllowedInTheCategory(t *testing.T) {
	f := newFixture(t)
	registered := f.registerItem(t, "剣")
	weapon := then(registered, decide(t, card.ChangeItemEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effecttest.AttackModifier(10))}, registered...))
	effectsCommand := card.ChangeItemEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effecttest.HitPointsModifier(10))}
	categoryCommand := card.ChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryArmor}

	_, effectsErr := effectsCommand.Decide(evolve(t, effectsCommand, registered...), changedAt)
	_, categoryErr := categoryCommand.Decide(evolve(t, categoryCommand, weapon...), changedAt)

	require.ErrorIs(t, effectsErr, card.ErrItemEffectNotAllowed)
	require.ErrorIs(t, categoryErr, card.ErrItemEffectNotAllowed)
}
