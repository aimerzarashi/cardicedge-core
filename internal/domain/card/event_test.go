package card_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
)

// 名前の変更は、前の名前・新しい名前・カードのタグを書く（前の名前のタグで手放したことを、新しい名前のタグで使ったことを残す）
func TestCardNameChangedEvent_TagsBothNamesAndTheCard(t *testing.T) {
	f := newFixture(t)
	event := &card.CardNameChangedEvent{PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id}

	require.Equal(t, []domain.Tag{card.CardNameTag(cardtest.Name(t, "ドラゴン")), card.CardNameTag(cardtest.Name(t, "竜")), card.CardNameOwnerTag(f.id)}, event.Tags())
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestCardEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")
	effects := effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 70), effecttest.NullifyReceivedDamage(t, "fire"), effect.NewForbidInvasionEffect())
	events := slices.Concat(creature, item[:1], spell[:1])
	collect := func(emitted []domain.Event) {
		require.Len(t, emitted, 1)
		events = append(events, emitted...)
	}
	collect(f.publish(t, f.draft(t)...))
	collect(f.retire(t, f.published(t)...))
	collect(decide(t, card.CardChangeCostBoundary(f.id), card.DecideCardChangeCost, card.CardChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.CardChangeRarityBoundary(f.id), card.DecideCardChangeRarity, card.CardChangeRarityCommand{CardID: f.id, Rarity: card.RarityStrange, ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.CardChangeCreatureElementsBoundary(f.id), card.DecideCardChangeCreatureElements, card.CardChangeCreatureElementsCommand{CardID: f.id, Elements: cardtest.CreatureElements(t, "wind", "fire"), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.CardChangeCreatureStatsBoundary(f.id), card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.CardChangeCreatureItemRestrictionsBoundary(f.id), card.DecideCardChangeCreatureItemRestrictions, card.CardChangeCreatureItemRestrictionsCommand{CardID: f.id, ItemRestrictions: cardtest.ItemRestrictions(t, "armor", "scroll"), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.CardChangeCreaturePlacementRestrictionsBoundary(f.id), card.DecideCardChangeCreaturePlacementRestrictions, card.CardChangeCreaturePlacementRestrictionsCommand{CardID: f.id, PlacementRestrictions: cardtest.PlacementRestrictions(t, "fire", "wind"), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.CardChangeCreatureEffectsBoundary(f.id), card.DecideCardChangeCreatureEffects, card.CardChangeCreatureEffectsCommand{CardID: f.id, Effects: effects, ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.CardChangeItemCategoryBoundary(f.id), card.DecideCardChangeItemCategory, card.CardChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryScroll, ChangedByOperatorID: f.operatorID}, item...))
	collect(decide(t, card.CardChangeItemEffectsBoundary(f.id), card.DecideCardChangeItemEffects, card.CardChangeItemEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effecttest.AttackMultiplier(t, 150, "water")), ChangedByOperatorID: f.operatorID}, item...))
	collect(decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID}, spell...))
	collect(f.rename(t, "竜", creature...))
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range card.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}

	require.Len(t, events, len(decoders))
	for _, event := range events {
		t.Run(event.EventType().String(), func(t *testing.T) {
			payload, err := domain.MarshalPayload(event)
			require.NoError(t, err)

			restored, err := decoders[event.EventType()](event.GetMeta(), event.SchemaVersion(), payload)

			require.NoError(t, err)
			require.Equal(t, event, restored)
		})
	}
}
