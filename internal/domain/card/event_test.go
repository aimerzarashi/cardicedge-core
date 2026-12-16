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
func TestNameChangedEvent_TagsBothNamesAndTheCard(t *testing.T) {
	f := newFixture(t)
	event := &card.NameChangedEvent{PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id}

	require.Equal(t, []domain.Tag{card.NameTag(cardtest.Name(t, "ドラゴン")), card.NameTag(cardtest.Name(t, "竜")), card.NameOwnerTag(f.id)}, event.Tags())
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestEvents_PayloadRoundTrips(t *testing.T) {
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
	collect(decide(t, card.ChangeCostBoundary(f.id), card.DecideChangeCost, card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeRarityBoundary(f.id), card.DecideChangeRarity, card.ChangeRarityCommand{CardID: f.id, Rarity: card.RarityStrange, ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreatureElementsBoundary(f.id), card.DecideChangeCreatureElements, card.ChangeCreatureElementsCommand{CardID: f.id, Elements: cardtest.CreatureElements(t, "wind", "fire"), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreatureStatsBoundary(f.id), card.DecideChangeCreatureStats, card.ChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreatureItemRestrictionsBoundary(f.id), card.DecideChangeCreatureItemRestrictions, card.ChangeCreatureItemRestrictionsCommand{CardID: f.id, ItemRestrictions: cardtest.ItemRestrictions(t, "armor", "scroll"), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreaturePlacementRestrictionsBoundary(f.id), card.DecideChangeCreaturePlacementRestrictions, card.ChangeCreaturePlacementRestrictionsCommand{CardID: f.id, PlacementRestrictions: cardtest.PlacementRestrictions(t, "fire", "wind"), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreatureEffectsBoundary(f.id), card.DecideChangeCreatureEffects, card.ChangeCreatureEffectsCommand{CardID: f.id, Effects: effects, ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeItemCategoryBoundary(f.id), card.DecideChangeItemCategory, card.ChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryScroll, ChangedByOperatorID: f.operatorID}, item...))
	collect(decide(t, card.ChangeItemEffectsBoundary(f.id), card.DecideChangeItemEffects, card.ChangeItemEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effecttest.AttackMultiplier(t, 150, "water")), ChangedByOperatorID: f.operatorID}, item...))
	collect(decide(t, card.ChangeSpellEffectBoundary(f.id), card.DecideChangeSpellEffect, card.ChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID}, spell...))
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
