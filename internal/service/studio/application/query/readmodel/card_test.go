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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

func TestCard_RegisteredAndNameEventsMakeDraftRowOfTheKind(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		decide   func(card.ID, uuid.UUID, operator.ID) ([]domain.Event, error)
		cardType readmodel.CardType
		creature *readmodel.CreatureMetadata
		item     *readmodel.ItemMetadata
		spell    *readmodel.SpellMetadata
	}{
		"creature": {
			decide: func(cardID card.ID, publicID uuid.UUID, by operator.ID) ([]domain.Event, error) {
				return card.DecideCardRegisterCreature(card.CardRegisterCreatureState{}, card.CardRegisterCreatureCommand{CardID: cardID, PublicID: publicID, RegisteredByOperatorID: by}, at)
			},
			cardType: readmodel.CardTypeCreature,
			creature: &readmodel.CreatureMetadata{Elements: []string{"neutral"}, Attack: 10, HitPoints: 10, ItemRestrictions: []string{}, PlacementRestrictions: []string{}, Effects: []readmodel.EffectMetadata{}},
		},
		"item": {
			decide: func(cardID card.ID, publicID uuid.UUID, by operator.ID) ([]domain.Event, error) {
				return card.DecideCardRegisterItem(card.CardRegisterItemState{}, card.CardRegisterItemCommand{CardID: cardID, PublicID: publicID, RegisteredByOperatorID: by}, at)
			},
			cardType: readmodel.CardTypeItem,
			item:     &readmodel.ItemMetadata{Category: "weapon", Effects: []readmodel.EffectMetadata{}},
		},
		"spell": {
			decide: func(cardID card.ID, publicID uuid.UUID, by operator.ID) ([]domain.Event, error) {
				return card.DecideCardRegisterSpell(card.CardRegisterSpellState{}, card.CardRegisterSpellCommand{CardID: cardID, PublicID: publicID, RegisteredByOperatorID: by}, at)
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

			state := readmodel.Card{}.Evolve(5, registered[0]).Evolve(6, cardNameRegistered(t, "Ｄragon", at))

			metadata := readmodel.CardMetadata{
				ID: publicID, Name: "Ｄragon", Status: readmodel.CardStatusDraft, Cost: 10, Rarity: "normal",
				Creature: tt.creature, Item: tt.item, Spell: tt.spell,
				// 名前のイベントでも進める（名前の変更のコマンドが、このカードの名前のイベントの位置と比べるため）
				Revision:     6,
				RegisteredAt: at, UpdatedAt: at,
			}
			require.Equal(t, readmodel.Card{
				CardID:   publicID,
				CardType: tt.cardType,
				Status:   readmodel.CardStatusDraft,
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

	evolved := state.Evolve(9, &operator.OperatorRegisteredEvent{})

	require.Equal(t, state, evolved)
}

// 公開・使用不可のイベントは、状態の列と metadata の状態・revision・最後に変更した日時と人を変える（登録した日時と人は変えない）
func TestCard_EvolvesStatusFromPublishedAndRetired(t *testing.T) {
	registeredAt := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	publishedAt := registeredAt.Add(time.Hour)
	retiredAt := publishedAt.Add(time.Hour)
	registered := registeredCreatureRow(t, registeredAt)

	afterPublished := registered.Evolve(7, &card.CardPublishedEvent{EventMeta: domain.NewEventMeta(publishedAt), CardID: cardtest.ID(t, 1), PublishedByOperatorID: mustOperatorID(t, 11)})
	afterRetired := afterPublished.Evolve(9, &card.CardRetiredEvent{EventMeta: domain.NewEventMeta(retiredAt), CardID: cardtest.ID(t, 1), RetiredByOperatorID: mustOperatorID(t, 12)})

	require.Equal(t, readmodel.CardStatusPublished, afterPublished.Status)
	require.Equal(t, readmodel.CardStatusPublished, afterPublished.Metadata.Status)
	require.Equal(t, int64(7), afterPublished.Metadata.Revision)
	require.Equal(t, publishedAt, afterPublished.Metadata.UpdatedAt)
	require.Equal(t, mustOperatorID(t, 11), afterPublished.UpdatedBy)
	require.Equal(t, readmodel.CardStatusRetired, afterRetired.Status)
	require.Equal(t, readmodel.CardStatusRetired, afterRetired.Metadata.Status)
	require.Equal(t, int64(9), afterRetired.Metadata.Revision)
	require.Equal(t, retiredAt, afterRetired.Metadata.UpdatedAt)
	require.Equal(t, mustOperatorID(t, 12), afterRetired.UpdatedBy)
	require.Equal(t, registeredAt, afterRetired.Metadata.RegisteredAt)
	require.Equal(t, mustOperatorID(t, 10), afterRetired.RegisteredBy)
}

func TestCard_EvolvesSpecFromCostAndRarityChanged(t *testing.T) {
	registeredAt := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	changedAt := registeredAt.Add(time.Hour)
	rare, err := card.NewRarity("rare")
	require.NoError(t, err)
	meta := domain.NewEventMeta(changedAt)

	after := registeredCreatureRow(t, registeredAt).
		Evolve(7, &card.CardCostChangedEvent{EventMeta: meta, CardID: cardtest.ID(t, 1), Cost: cardtest.Cost(t, 30), ChangedByOperatorID: mustOperatorID(t, 11)}).
		Evolve(8, &card.CardRarityChangedEvent{EventMeta: meta, CardID: cardtest.ID(t, 1), Rarity: rare, ChangedByOperatorID: mustOperatorID(t, 12)})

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
		Evolve(7, &card.CardNameChangedEvent{EventMeta: domain.NewEventMeta(changedAt), CardID: cardtest.ID(t, 1), Name: cardtest.Name(t, "Ｗyrm"), ChangedByOperatorID: mustOperatorID(t, 11)})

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
		Evolve(7, &card.CardCreatureElementsChangedEvent{EventMeta: meta, CardID: cardID, Elements: cardtest.CreatureElements(t, "wind", "fire"), ChangedByOperatorID: by}).
		Evolve(8, &card.CardCreatureStatsChangedEvent{EventMeta: meta, CardID: cardID, Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50), ChangedByOperatorID: by}).
		Evolve(9, &card.CardCreatureItemRestrictionsChangedEvent{EventMeta: meta, CardID: cardID, ItemRestrictions: cardtest.ItemRestrictions(t, "armor", "scroll"), ChangedByOperatorID: by}).
		Evolve(10, &card.CardCreaturePlacementRestrictionsChangedEvent{EventMeta: meta, CardID: cardID, PlacementRestrictions: cardtest.PlacementRestrictions(t, "fire"), ChangedByOperatorID: by}).
		Evolve(11, &card.CardCreatureEffectsChangedEvent{EventMeta: meta, CardID: cardID, Effects: effects, ChangedByOperatorID: by})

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
	require.Equal(t, int64(11), after.Metadata.Revision)
	// 前の状態の値を書き換えない（投影が途中の状態を持ち回るため）
	require.Equal(t, &readmodel.CreatureMetadata{Elements: []string{"neutral"}, Attack: 10, HitPoints: 10, ItemRestrictions: []string{}, PlacementRestrictions: []string{}, Effects: []readmodel.EffectMetadata{}}, registered.Metadata.Creature)
}

func TestCard_EvolvesItemSpecFromItemChanges(t *testing.T) {
	at := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	meta := domain.NewEventMeta(at.Add(time.Hour))
	cardID := cardtest.ID(t, 1)
	by := mustOperatorID(t, 11)
	registeredEvents, err := card.DecideCardRegisterItem(card.CardRegisterItemState{}, card.CardRegisterItemCommand{CardID: cardID, PublicID: uuid.New(), RegisteredByOperatorID: mustOperatorID(t, 10)}, at)
	require.NoError(t, err)
	registered := readmodel.Card{}.Evolve(5, registeredEvents[0])
	effects := effecttest.Effects(t, effecttest.AttackOverride(t, 30), effect.NewNullifyOpponentTerrainEffect(), effecttest.AttackMultiplier(t, 150, "water", "fire"))

	after := registered.
		Evolve(7, &card.CardItemCategoryChangedEvent{EventMeta: meta, CardID: cardID, Category: cardtest.ItemCategory(t, "scroll"), ChangedByOperatorID: by}).
		Evolve(8, &card.CardItemEffectsChangedEvent{EventMeta: meta, CardID: cardID, Effects: effects, ChangedByOperatorID: by})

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
	cardID := cardtest.ID(t, 1)
	registeredEvents, err := card.DecideCardRegisterSpell(card.CardRegisterSpellState{}, card.CardRegisterSpellCommand{CardID: cardID, PublicID: uuid.New(), RegisteredByOperatorID: mustOperatorID(t, 10)}, at)
	require.NoError(t, err)
	registered := readmodel.Card{}.Evolve(5, registeredEvents[0])
	count, err := effect.NewDrawCount(2)
	require.NoError(t, err)

	after := registered.Evolve(7, &card.CardSpellEffectChangedEvent{
		EventMeta: domain.NewEventMeta(at.Add(time.Hour)), CardID: cardID, Effect: effect.NewDrawCardsSpellEffect(count), ChangedByOperatorID: mustOperatorID(t, 11),
	})

	drawTwo := readmodel.SpellEffectMetadata{DrawCards: &readmodel.SpellDrawCardsMetadata{Count: 2}}
	require.Equal(t, &readmodel.SpellMetadata{Effect: drawTwo}, after.Metadata.Spell)
	require.Equal(t, int64(7), after.Metadata.Revision)
	require.Equal(t, mustOperatorID(t, 11), after.UpdatedBy)
	// 前の状態の値を書き換えない（投影が途中の状態を持ち回るため）
	require.Equal(t, &readmodel.SpellMetadata{}, registered.Metadata.Spell)
}

func TestNewCardStatus_RejectsUnknownValue(t *testing.T) {
	_, err := readmodel.NewCardStatus("archived")

	require.Error(t, err)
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

// 位置 5 で登録し、位置 6 で名前を付けたクリーチャーの行
func registeredCreatureRow(t *testing.T, at time.Time) readmodel.Card {
	t.Helper()
	events, err := card.DecideCardRegisterCreature(card.CardRegisterCreatureState{}, card.CardRegisterCreatureCommand{CardID: cardtest.ID(t, 1), PublicID: uuid.New(), RegisteredByOperatorID: mustOperatorID(t, 10)}, at)
	require.NoError(t, err)
	return readmodel.Card{}.Evolve(5, events[0]).Evolve(6, cardNameRegistered(t, "Dragon", at))
}

func cardNameRegistered(t *testing.T, name string, at time.Time) *card.CardNameRegisteredEvent {
	t.Helper()
	return &card.CardNameRegisteredEvent{EventMeta: domain.NewEventMeta(at), Name: cardtest.Name(t, name), CardID: cardtest.ID(t, 1)}
}
