package readmodel_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

func TestCard_RegisteredMakesAvailableUnpublishedRowOfTheKindWithTheName(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	unregistered := card.Unregistered{}
	tests := map[string]struct {
		decide   func(card.ID, uuid.UUID, operator.ID) ([]domain.Event, error)
		cardType readmodel.CardType
		creature *readmodel.CreatureMetadata
		item     *readmodel.ItemMetadata
		spell    *readmodel.SpellMetadata
	}{
		"creature": {
			decide: func(cardID card.ID, publicID uuid.UUID, by operator.ID) ([]domain.Event, error) {
				return card.RegisterCreatureCommand{CardID: cardID, PublicID: publicID, Name: cardtest.Name(t, "Ｄragon"), RegisteredByOperatorID: by}.Decide(card.RegisterCreatureState{Lifecycle: unregistered}, at)
			},
			cardType: readmodel.CardTypeCreature,
			creature: &readmodel.CreatureMetadata{Elements: []string{"neutral"}, Attack: 10, HitPoints: 10, ItemRestrictions: []string{}, PlacementRestrictions: []string{}, Effects: []readmodel.EffectMetadata{}},
		},
		"item": {
			decide: func(cardID card.ID, publicID uuid.UUID, by operator.ID) ([]domain.Event, error) {
				return card.RegisterItemCommand{CardID: cardID, PublicID: publicID, Name: cardtest.Name(t, "Ｄragon"), RegisteredByOperatorID: by}.Decide(card.RegisterItemState{Lifecycle: unregistered}, at)
			},
			cardType: readmodel.CardTypeItem,
			item:     &readmodel.ItemMetadata{Category: "weapon", Effects: []readmodel.EffectMetadata{}},
		},
		"spell": {
			decide: func(cardID card.ID, publicID uuid.UUID, by operator.ID) ([]domain.Event, error) {
				return card.RegisterSpellCommand{CardID: cardID, PublicID: publicID, Name: cardtest.Name(t, "Ｄragon"), RegisteredByOperatorID: by}.Decide(card.RegisterSpellState{Lifecycle: unregistered}, at)
			},
			cardType: readmodel.CardTypeSpell,
			spell:    &readmodel.SpellMetadata{},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			publicID := uuid.New()
			by := mustOperatorID(t, 10)
			registered, err := tt.decide(cardtest.ID(t, 1), publicID, by)
			require.NoError(t, err)

			state := readmodel.Card{}.Evolve(6, registered[0])

			metadata := readmodel.CardMetadata{
				ID: publicID, Name: "Ｄragon", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Cost: 10, Rarity: "normal",
				Creature: tt.creature, Item: tt.item, Spell: tt.spell,
				Revision:     6,
				RegisteredAt: at, UpdatedAt: at,
			}
			require.Equal(t, readmodel.Card{
				CardID:       publicID,
				CardType:     tt.cardType,
				Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished,
				// 並べ替え・検索は正規化した名前、表示は入力どおりの名前
				SortName: "dragon",
				Metadata: metadata,
				// 登録の直後は、更新した人も登録した人
				RegisteredBy: by, UpdatedBy: by,
			}, state)
		})
	}
}

func TestCard_IgnoresEventsOfOtherKinds(t *testing.T) {
	state := readmodel.Card{CardID: uuid.New(), CardType: readmodel.CardTypeCreature}

	evolved := state.Evolve(9, &operator.RegisteredEvent{})

	require.Equal(t, state, evolved)
}

// 公開・使用不可のイベントは、状態の列と metadata の状態・revision・最後に変更した日時と人を変える（登録した日時と人は変えない）
func TestCard_EvolvesPublicationAndAvailability(t *testing.T) {
	registeredAt := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	publishedAt := registeredAt.Add(time.Hour)
	unavailableAt := publishedAt.Add(time.Hour)
	registered := registeredCreatureRow(t, registeredAt)

	afterPublished := registered.Evolve(7, &card.CreaturePublishedEvent{EventMeta: domain.NewEventMeta(publishedAt), CardID: cardtest.ID(t, 1), PublishedByOperatorID: mustOperatorID(t, 11)})
	afterUnavailable := afterPublished.Evolve(9, &card.AvailabilityChangedEvent{EventMeta: domain.NewEventMeta(unavailableAt), CardID: cardtest.ID(t, 1), Availability: master.AvailabilityUnavailable, ChangedByOperatorID: mustOperatorID(t, 12)})

	require.Equal(t, readmodel.PublicationPublished, afterPublished.Publication)
	require.Equal(t, readmodel.PublicationPublished, afterPublished.Metadata.Publication)
	require.Equal(t, int64(7), afterPublished.Metadata.Revision)
	require.Equal(t, publishedAt, afterPublished.Metadata.UpdatedAt)
	require.Equal(t, mustOperatorID(t, 11), afterPublished.UpdatedBy)
	require.Equal(t, readmodel.AvailabilityUnavailable, afterUnavailable.Availability)
	require.Equal(t, readmodel.PublicationChanged, afterUnavailable.Publication)
	require.Equal(t, readmodel.AvailabilityUnavailable, afterUnavailable.Metadata.Availability)
	require.Equal(t, readmodel.PublicationChanged, afterUnavailable.Metadata.Publication)
	require.Equal(t, int64(9), afterUnavailable.Metadata.Revision)
	require.Equal(t, unavailableAt, afterUnavailable.Metadata.UpdatedAt)
	require.Equal(t, mustOperatorID(t, 12), afterUnavailable.UpdatedBy)
	require.Equal(t, registeredAt, afterUnavailable.Metadata.RegisteredAt)
	require.Equal(t, mustOperatorID(t, 10), afterUnavailable.RegisteredBy)
}

func TestCard_EvolvesSpecFromCostAndRarityChanged(t *testing.T) {
	registeredAt := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	changedAt := registeredAt.Add(time.Hour)
	rare, err := card.NewRarity("rare")
	require.NoError(t, err)
	meta := domain.NewEventMeta(changedAt)

	after := registeredCreatureRow(t, registeredAt).
		Evolve(7, &card.CostChangedEvent{EventMeta: meta, CardID: cardtest.ID(t, 1), Cost: cardtest.Cost(t, 30), ChangedByOperatorID: mustOperatorID(t, 11)}).
		Evolve(8, &card.RarityChangedEvent{EventMeta: meta, CardID: cardtest.ID(t, 1), Rarity: rare, ChangedByOperatorID: mustOperatorID(t, 12)})

	require.Equal(t, 30, after.Metadata.Cost)
	require.Equal(t, "rare", after.Metadata.Rarity)
	require.Equal(t, int64(8), after.Metadata.Revision)
	require.Equal(t, changedAt, after.Metadata.UpdatedAt)
	require.Equal(t, mustOperatorID(t, 12), after.UpdatedBy)
}

func TestCard_EvolvesNameFromNameChanged(t *testing.T) {
	registeredAt := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	changedAt := registeredAt.Add(time.Hour)

	after := registeredCreatureRow(t, registeredAt).
		Evolve(7, &card.NameChangedEvent{EventMeta: domain.NewEventMeta(changedAt), CardID: cardtest.ID(t, 1), Name: cardtest.Name(t, "Ｗyrm"), ChangedByOperatorID: mustOperatorID(t, 11)})

	require.Equal(t, "Ｗyrm", after.Metadata.Name)
	require.Equal(t, "wyrm", after.SortName)
	require.Equal(t, int64(7), after.Metadata.Revision)
	require.Equal(t, changedAt, after.Metadata.UpdatedAt)
	require.Equal(t, mustOperatorID(t, 11), after.UpdatedBy)
}

func TestCard_EvolvesCreatureSpecFromCreatureChanges(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	meta := domain.NewEventMeta(at.Add(time.Hour))
	cardID := cardtest.ID(t, 1)
	by := mustOperatorID(t, 11)
	registered := registeredCreatureRow(t, at)
	effects := effecttest.Effects(t,
		effecttest.AttackModifier(-10), effecttest.HitPointsModifier(20), effecttest.AttackOverrideRange(t, 10, 70), effecttest.HitPointsOverrideRange(t, 10, 70),
		effect.NewStrikeFirstEffect(), effect.NewStrikeLastEffect(), effecttest.NullifyReceivedDamage(t, "fire", "earth"), effecttest.TollMultiplier(t, 150),
		effect.NewForbidInvasionEffect(), effect.NewForbidMovementEffect(),
	)

	after := registered.
		Evolve(7, &card.CreatureElementsChangedEvent{EventMeta: meta, CardID: cardID, Elements: cardtest.CreatureElements(t, "wind", "fire"), ChangedByOperatorID: by}).
		Evolve(8, &card.CreatureStatsChangedEvent{EventMeta: meta, CardID: cardID, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50), ChangedByOperatorID: by}).
		Evolve(9, &card.CreatureRestrictionsChangedEvent{
			EventMeta: meta, CardID: cardID, ItemRestrictions: cardtest.ItemRestrictions(t, "armor", "scroll"),
			PlacementRestrictions: cardtest.PlacementRestrictions(t, "fire"), ChangedByOperatorID: by,
		}).
		Evolve(10, &card.CreatureEffectsChangedEvent{EventMeta: meta, CardID: cardID, Effects: effects, ChangedByOperatorID: by})

	empty := &readmodel.EmptyEffectMetadata{}
	// 効果はすべての種類が、domain と同じ形の metadata になる（game との約束。core#178）
	require.Equal(t, &readmodel.CreatureMetadata{
		Elements: []string{"fire", "wind"}, Attack: 30, HitPoints: 50, ItemRestrictions: []string{"armor", "scroll"}, PlacementRestrictions: []string{"fire"},
		Effects: []readmodel.EffectMetadata{
			{AttackModifier: &readmodel.ValueEffectMetadata{Value: -10}},
			{HitPointsModifier: &readmodel.ValueEffectMetadata{Value: 20}},
			{AttackOverride: &readmodel.RangeEffectMetadata{Minimum: 10, Maximum: 70}},
			{HitPointsOverride: &readmodel.RangeEffectMetadata{Minimum: 10, Maximum: 70}},
			{StrikeFirst: empty},
			{StrikeLast: empty},
			{NullifyReceivedDamage: &readmodel.ConstrainedEffectMetadata{Constraints: []readmodel.ConstraintMetadata{
				{OpponentCreatureElement: &readmodel.OpponentCreatureElementConstraintMetadata{Elements: []string{"fire", "earth"}}},
			}}},
			{TollMultiplier: &readmodel.PercentEffectMetadata{Percent: 150}},
			{ForbidInvasion: empty},
			{ForbidMovement: empty},
		},
	}, after.Metadata.Creature)
	require.Equal(t, int64(10), after.Metadata.Revision)
	// 前の状態の値を書き換えない（投影が途中の状態を持ち回るため）
	require.Equal(t, &readmodel.CreatureMetadata{Elements: []string{"neutral"}, Attack: 10, HitPoints: 10, ItemRestrictions: []string{}, PlacementRestrictions: []string{}, Effects: []readmodel.EffectMetadata{}}, registered.Metadata.Creature)
}

func TestCard_EvolvesItemSpecFromItemChanges(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	unregistered := card.Unregistered{}
	meta := domain.NewEventMeta(at.Add(time.Hour))
	cardID := cardtest.ID(t, 1)
	by := mustOperatorID(t, 11)
	registeredEvents, err := card.RegisterItemCommand{CardID: cardID, PublicID: uuid.New(), RegisteredByOperatorID: mustOperatorID(t, 10)}.Decide(card.RegisterItemState{Lifecycle: unregistered}, at)
	require.NoError(t, err)
	registered := readmodel.Card{}.Evolve(5, registeredEvents[0])
	effects := effecttest.Effects(t, effecttest.AttackOverride(t, 30), effect.NewNullifyOpponentTerrainEffect(), effecttest.AttackMultiplier(t, 150, "water", "fire"))

	after := registered.
		Evolve(7, &card.ItemCategoryChangedEvent{EventMeta: meta, CardID: cardID, Category: cardtest.ItemCategory(t, "scroll"), ChangedByOperatorID: by}).
		Evolve(8, &card.ItemEffectsChangedEvent{EventMeta: meta, CardID: cardID, Effects: effects, ChangedByOperatorID: by})

	require.Equal(t, &readmodel.ItemMetadata{Category: "scroll", Effects: []readmodel.EffectMetadata{
		{AttackOverride: &readmodel.RangeEffectMetadata{Minimum: 30, Maximum: 30}},
		{NullifyOpponentTerrainEffect: &readmodel.EmptyEffectMetadata{}},
		{AttackMultiplier: &readmodel.PercentEffectMetadata{Percent: 150, Constraints: []readmodel.ConstraintMetadata{
			{OpponentCreatureElement: &readmodel.OpponentCreatureElementConstraintMetadata{Elements: []string{"fire", "water"}}},
		}}},
	}}, after.Metadata.Item)
	require.Equal(t, int64(8), after.Metadata.Revision)
	// 元の状態の入れ子を書き換えない
	require.Equal(t, "weapon", registered.Metadata.Item.Category)
}

func TestCard_EvolvesSpellEffectFromEffectChanged(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	unregistered := card.Unregistered{}
	cardID := cardtest.ID(t, 1)
	registeredEvents, err := card.RegisterSpellCommand{CardID: cardID, PublicID: uuid.New(), RegisteredByOperatorID: mustOperatorID(t, 10)}.Decide(card.RegisterSpellState{Lifecycle: unregistered}, at)
	require.NoError(t, err)
	registered := readmodel.Card{}.Evolve(5, registeredEvents[0])
	count, err := effect.NewDrawCount(2)
	require.NoError(t, err)

	after := registered.Evolve(7, &card.SpellEffectChangedEvent{
		EventMeta: domain.NewEventMeta(at.Add(time.Hour)), CardID: cardID, Effect: effect.NewDrawCardsSpellEffect(count), ChangedByOperatorID: mustOperatorID(t, 11),
	})

	drawTwo := readmodel.SpellEffectMetadata{DrawCards: &readmodel.SpellDrawCardsMetadata{Count: 2}}
	require.Equal(t, &readmodel.SpellMetadata{Effect: drawTwo}, after.Metadata.Spell)
	require.Equal(t, int64(7), after.Metadata.Revision)
	require.Equal(t, mustOperatorID(t, 11), after.UpdatedBy)
	// 前の状態の値を書き換えない（投影が途中の状態を持ち回るため）
	require.Equal(t, &readmodel.SpellMetadata{}, registered.Metadata.Spell)
}

// 効果の JSON は domain の effect.SpellEffect と同じ形（game が読む約束。効果なしは {}）
func TestSpellMetadata_EffectJSONMatchesTheDomainEffect(t *testing.T) {
	var none readmodel.SpellEffectMetadata
	drawOne := readmodel.SpellEffectMetadata{DrawCards: &readmodel.SpellDrawCardsMetadata{Count: 1}}
	tests := map[string]struct {
		effect readmodel.SpellEffectMetadata
		want   string
	}{
		"no_effect":  {effect: none, want: `{"effect":{}}`},
		"draw_cards": {effect: drawOne, want: `{"effect":{"draw_cards":{"count":1}}}`},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(readmodel.SpellMetadata{Effect: tt.effect})
			require.NoError(t, err)
			require.JSONEq(t, tt.want, string(raw))
		})
	}
}

// 位置 6 で名前を付けて登録したクリーチャーの行
func registeredCreatureRow(t *testing.T, at time.Time) readmodel.Card {
	t.Helper()
	unregistered := card.Unregistered{}
	events, err := card.RegisterCreatureCommand{
		CardID: cardtest.ID(t, 1), PublicID: uuid.New(), Name: cardtest.Name(t, "Dragon"), RegisteredByOperatorID: mustOperatorID(t, 10),
	}.Decide(card.RegisterCreatureState{Lifecycle: unregistered}, at)
	require.NoError(t, err)
	return readmodel.Card{}.Evolve(6, events[0])
}
