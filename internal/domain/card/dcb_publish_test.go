package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// 公開した時点の姿を、種類ごとのイベントでまるごと持つ
func TestDecidePublish_EmitsTheSnapshotOfEachKind(t *testing.T) {
	f := newFixture(t)
	meta := domain.NewEventMeta(changedAt)
	creature := f.registerCreature(t, "ドラゴン")
	creature = then(creature, decide(t, card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, creature...))
	creature = then(creature, f.rename(t, "火竜", creature...))
	spell := f.registerSpell(t, "雷")
	spell = then(spell, decide(t, card.ChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2)}, spell...))

	require.Equal(t, []domain.Event{&card.CreaturePublishedEvent{
		EventMeta: meta, CardID: f.id, Name: cardtest.Name(t, "火竜"), Availability: master.AvailabilityAvailable,
		Cost: cardtest.Cost(t, 30), Rarity: card.DefaultRarity, Elements: card.DefaultCreatureElements(),
		Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints,
		ItemRestrictions: card.DefaultItemRestrictions(), PlacementRestrictions: card.DefaultPlacementRestrictions(),
		Effects: effect.DefaultEffects(), PublishedByOperatorID: f.operatorID,
	}}, f.publish(t, creature...))
	require.Equal(t, []domain.Event{&card.ItemPublishedEvent{
		EventMeta: meta, CardID: f.id, Name: cardtest.Name(t, "剣"), Availability: master.AvailabilityAvailable,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Category: card.DefaultItemCategory,
		Effects: effect.DefaultEffects(), PublishedByOperatorID: f.operatorID,
	}}, f.publish(t, f.registerItem(t, "剣")...))
	require.Equal(t, []domain.Event{&card.SpellPublishedEvent{
		EventMeta: meta, CardID: f.id, Name: cardtest.Name(t, "雷"), Availability: master.AvailabilityAvailable,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Effect: drawCards(t, 2), PublishedByOperatorID: f.operatorID,
	}}, f.publish(t, spell...))
}

// 公開のタグだけを書き、中身が同じでも公開するたびに出す
func TestDecidePublish_EmitsTheSnapshotEveryTime(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.published(t)...)

	require.Len(t, events, 1)
	require.Equal(t, []domain.Tag{card.PublicationTag(f.id)}, events[0].WriteTags())
}

// 効果の無いスペルは、使用可では公開できない。使用不可なら確かめない（使用不可になったことを game に伝えるため）
func TestDecidePublish_RequiresSpellEffectOnlyWhenAvailable(t *testing.T) {
	f := newFixture(t)
	command := card.PublishCommand{CardID: f.id, PublishedByOperatorID: f.operatorID}
	available := f.registerSpell(t, "雷")
	unavailable := then(available, f.changeAvailability(t, master.AvailabilityUnavailable, available...))

	_, err := command.Decide(evolve(t, command, available...), changedAt)
	events := f.publish(t, unavailable...)

	require.ErrorIs(t, err, card.ErrSpellEffectMissing)
	require.Equal(t, master.AvailabilityUnavailable, events[0].(*card.SpellPublishedEvent).Availability)
}

func TestDecidePublish_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)
	command := card.PublishCommand{CardID: f.id}

	_, err := command.Decide(evolve(t, command), changedAt)

	require.ErrorIs(t, err, card.ErrCardNotFound)
}
