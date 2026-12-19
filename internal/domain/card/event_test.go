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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// 名前の変更は、前の名前・新しい名前・カードのタグを書く（前の名前のタグで手放したことを、新しい名前のタグで使ったことを残す）
func TestNameChangedEvent_TagsBothNamesAndTheCard(t *testing.T) {
	f := newFixture(t)
	event := &card.NameChangedEvent{PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id}

	require.Equal(t, []domain.Tag{card.NameTag(cardtest.Name(t, "ドラゴン")), card.NameTag(cardtest.Name(t, "竜")), card.NameOwnerTag(f.id)}, event.WriteTags())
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
	collect(f.publish(t, creature...))
	collect(f.publish(t, item...))
	collect(f.publish(t, then(spell, decide(t, card.ChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2)}, spell...))...))
	collect(f.changeAvailability(t, master.AvailabilityUnavailable, creature...))
	collect(decide(t, card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeRarityCommand{CardID: f.id, Rarity: card.RarityStrange, ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreatureElementsCommand{CardID: f.id, Elements: cardtest.CreatureElements(t, "wind", "fire"), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreatureStatsCommand{CardID: f.id, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50), ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeCreatureRestrictionsCommand{
		CardID:                f.id,
		ItemRestrictions:      cardtest.ItemRestrictions(t, "armor", "scroll"),
		PlacementRestrictions: cardtest.PlacementRestrictions(t, "fire", "wind"),
		ChangedByOperatorID:   f.operatorID,
	}, creature...))
	collect(decide(t, card.ChangeCreatureEffectsCommand{CardID: f.id, Effects: effects, ChangedByOperatorID: f.operatorID}, creature...))
	collect(decide(t, card.ChangeItemCategoryCommand{CardID: f.id, Category: card.ItemCategoryScroll, ChangedByOperatorID: f.operatorID}, item...))
	collect(decide(t, card.ChangeItemEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effecttest.AttackMultiplier(t, 150, "water")), ChangedByOperatorID: f.operatorID}, item...))
	collect(decide(t, card.ChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID}, spell...))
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
