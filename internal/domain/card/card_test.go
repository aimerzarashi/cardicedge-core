package card_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
)

func TestNewName_TrimsSurroundingWhitespace(t *testing.T) {
	name, err := card.NewName(" \t　ドラゴン \n")

	require.NoError(t, err)
	require.Equal(t, "ドラゴン", name.String())
}

func TestNewName_AcceptsMaxLength(t *testing.T) {
	_, err := card.NewName(strings.Repeat("あ", card.MaxNameLength))

	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := []struct {
		name  string
		value string
		err   error
	}{
		{name: "empty", value: "", err: card.ErrNameEmpty},
		{name: "blank", value: " 　\t", err: card.ErrNameEmpty},
		{name: "too_long", value: strings.Repeat("あ", card.MaxNameLength+1), err: card.ErrNameTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := card.NewName(tt.value)

			require.ErrorIs(t, err, tt.err)
		})
	}
}

func TestNewStatus_ReadsKnownValues(t *testing.T) {
	for _, want := range []card.Status{card.StatusDraft, card.StatusPublished, card.StatusRetired} {
		status, err := card.NewStatus(want.String())

		require.NoError(t, err)
		require.Equal(t, want, status)
	}
}

func TestNewStatus_RejectsUnknownValue(t *testing.T) {
	_, err := card.NewStatus("archived")

	require.ErrorIs(t, err, card.ErrStatusUnknown)
}

func TestStatus_Publish(t *testing.T) {
	tests := []struct {
		name        string
		from        card.Status
		wantChanged bool
	}{
		{name: "draft", from: card.StatusDraft, wantChanged: true},
		{name: "retired", from: card.StatusRetired, wantChanged: true},
		{name: "published", from: card.StatusPublished, wantChanged: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next, changed, err := tt.from.Publish()

			require.NoError(t, err)
			require.Equal(t, card.StatusPublished, next)
			require.Equal(t, tt.wantChanged, changed)
		})
	}
}

func TestStatus_Retire(t *testing.T) {
	tests := []struct {
		name        string
		from        card.Status
		wantNext    card.Status
		wantChanged bool
		wantErr     error
	}{
		{name: "published", from: card.StatusPublished, wantNext: card.StatusRetired, wantChanged: true},
		{name: "retired", from: card.StatusRetired, wantNext: card.StatusRetired, wantChanged: false},
		{name: "draft", from: card.StatusDraft, wantNext: card.StatusDraft, wantErr: card.ErrInvalidStatusTransition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next, changed, err := tt.from.Retire()

			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.wantNext, next)
			require.Equal(t, tt.wantChanged, changed)
		})
	}
}

func TestNewCost_AcceptsZeroAndRejectsNegative(t *testing.T) {
	zero, err := card.NewCost(0)
	require.NoError(t, err)
	require.Equal(t, 0, zero.Int())

	_, negativeErr := card.NewCost(-1)
	require.ErrorIs(t, negativeErr, card.ErrCostNegative)
}

func TestNewRarity_ReadsKnownValues(t *testing.T) {
	for _, value := range []string{"normal", "strange", "rare", "extra"} {
		t.Run(value, func(t *testing.T) {
			rarity, err := card.NewRarity(value)
			require.NoError(t, err)
			require.Equal(t, value, rarity.String())
		})
	}
}

func TestNewRarity_RejectsUnknownValue(t *testing.T) {
	_, err := card.NewRarity("N")

	require.ErrorIs(t, err, card.ErrRarityUnknown)
}

func TestNewItemCategory_AcceptsOnlyTheKnownValues(t *testing.T) {
	for _, value := range []string{"weapon", "armor", "scroll"} {
		category, err := card.NewItemCategory(value)
		require.NoError(t, err)
		require.Equal(t, value, category.String())
	}
	_, err := card.NewItemCategory("shield")
	require.ErrorIs(t, err, card.ErrItemCategoryUnknown)
}

func TestNewCreatureElements_SortsIntoCanonicalOrder(t *testing.T) {
	elements, err := card.NewCreatureElements([]string{"wind", "water", "fire", "earth"})

	require.NoError(t, err)
	require.Equal(t, []string{"fire", "earth", "water", "wind"}, elements.Strings())
}

func TestNewCreatureElements_AcceptsNeutralAlone(t *testing.T) {
	elements, err := card.NewCreatureElements([]string{"neutral"})

	require.NoError(t, err)
	require.True(t, elements.Equal(card.DefaultCreatureElements()))
}

func TestNewCreatureElements_RejectsInvalidSets(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   error
	}{
		{name: "empty", values: nil, want: card.ErrCreatureElementsEmpty},
		{name: "unknown", values: []string{"light"}, want: card.ErrCreatureElementUnknown},
		{name: "neutral_mixed", values: []string{"neutral", "fire"}, want: card.ErrCreatureElementsNeutralMixed},
		{name: "duplicated", values: []string{"fire", "fire"}, want: card.ErrCreatureElementsDuplicated},
		{name: "duplicated_neutral", values: []string{"neutral", "neutral"}, want: card.ErrCreatureElementsDuplicated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := card.NewCreatureElements(tt.values)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestNewAttack_AcceptsZeroAndRejectsNegative(t *testing.T) {
	zero, err := card.NewAttack(0)
	require.NoError(t, err)
	require.Equal(t, 0, zero.Int())

	_, negativeErr := card.NewAttack(-1)
	require.ErrorIs(t, negativeErr, card.ErrAttackNegative)
}

func TestNewHitPoints_AcceptsOneAndRejectsZero(t *testing.T) {
	one, err := card.NewHitPoints(1)
	require.NoError(t, err)
	require.Equal(t, 1, one.Int())

	_, zeroErr := card.NewHitPoints(0)
	require.ErrorIs(t, zeroErr, card.ErrHitPointsTooSmall)
}

func TestNewItemRestrictions_SortsAndRejectsUnknownAndDuplicates(t *testing.T) {
	empty, err := card.NewItemRestrictions(nil)
	require.NoError(t, err)
	require.NotNil(t, empty)
	require.Empty(t, empty)

	sorted, err := card.NewItemRestrictions([]string{"scroll", "weapon"})
	require.NoError(t, err)
	require.Equal(t, []string{"weapon", "scroll"}, sorted.Strings())

	_, unknownErr := card.NewItemRestrictions([]string{"tool"})
	require.ErrorIs(t, unknownErr, card.ErrItemRestrictionUnknown)
	_, duplicatedErr := card.NewItemRestrictions([]string{"armor", "armor"})
	require.ErrorIs(t, duplicatedErr, card.ErrItemRestrictionsDuplicated)
}

func TestNewPlacementRestrictions_SortsAndRejectsNeutralUnknownAndDuplicates(t *testing.T) {
	empty, err := card.NewPlacementRestrictions(nil)
	require.NoError(t, err)
	require.NotNil(t, empty)
	require.Empty(t, empty)

	sorted, err := card.NewPlacementRestrictions([]string{"wind", "fire"})
	require.NoError(t, err)
	require.Equal(t, []string{"fire", "wind"}, sorted.Strings())

	_, neutralErr := card.NewPlacementRestrictions([]string{"neutral"})
	require.ErrorIs(t, neutralErr, card.ErrPlacementRestrictionUnknown)
	_, multiErr := card.NewPlacementRestrictions([]string{"multi"})
	require.ErrorIs(t, multiErr, card.ErrPlacementRestrictionUnknown)
	_, duplicatedErr := card.NewPlacementRestrictions([]string{"fire", "fire"})
	require.ErrorIs(t, duplicatedErr, card.ErrPlacementRestrictionsDuplicated)
}

func TestNewMaxDeckQuantity_RejectsNotPositive(t *testing.T) {
	_, err := card.NewMaxDeckQuantity(0)

	require.ErrorIs(t, err, card.ErrQuantityNotPositive)
}

func TestNewDeckTotalCount_RejectsNotPositive(t *testing.T) {
	_, err := card.NewDeckTotalCount(0)

	require.ErrorIs(t, err, card.ErrDeckTotalCountNotPositive)
}

// 持てる効果の表（2026-11-15 オーナー。core#178）。アイテムだけの種類（倍率・相手の地形効果を無効にする）は持てない
func TestCreatureAllowedEffectKinds_AreTheKindsOfTheSampleCreatures(t *testing.T) {
	require.Equal(t, []effect.Kind{
		effect.KindAttackModifier, effect.KindHitPointsModifier, effect.KindAttackOverride, effect.KindHitPointsOverride,
		effect.KindStrikeFirst, effect.KindStrikeLast, effect.KindNullifyReceivedDamage, effect.KindTollMultiplier,
		effect.KindForbidInvasion, effect.KindForbidMovement, effect.KindReturnToHandOnDestruction, effect.KindGainMagicOnDestruction,
		effect.KindUseCreatureAsItem,
	}, card.CreatureAllowedEffectKinds())
}

// 分類ごとに持てる効果の表（2026-11-14 オーナー）
func TestItemAllowedEffectKinds_AreTheKindsOfTheSampleItems(t *testing.T) {
	require.Equal(t, []effect.Kind{effect.KindAttackModifier, effect.KindAttackMultiplier}, card.ItemAllowedEffectKinds(card.ItemCategoryWeapon))
	require.Equal(t, []effect.Kind{effect.KindHitPointsModifier}, card.ItemAllowedEffectKinds(card.ItemCategoryArmor))
	require.Equal(t, []effect.Kind{effect.KindAttackOverride, effect.KindAttackMultiplier, effect.KindNullifyOpponentTerrainEffect}, card.ItemAllowedEffectKinds(card.ItemCategoryScroll))
}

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

// 登録の直後は準備中で、性能は種類ごとの既定の値
func TestEvolveCard_ReadsTheRegisteredCardAsDraftWithDefaults(t *testing.T) {
	f := newFixture(t)
	creature := f.registerCreature(t, "ドラゴン")
	item := f.registerItem(t, "剣")
	spell := f.registerSpell(t, "雷")

	require.Equal(t, card.StatusDraft, f.status(t, creature...))
	require.Equal(t, card.CardChangeCostState{Cost: card.DefaultCost}, evolve(t, card.CardChangeCostBoundary(f.id), item...))
	require.Equal(t, card.CardChangeCreatureStatsState{Creature: true, Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints}, evolve(t, card.CardChangeCreatureStatsBoundary(f.id), creature...))
	require.Equal(t, card.CardChangeItemEffectsState{Item: true, Category: card.DefaultItemCategory, Effects: effect.DefaultEffects()}, evolve(t, card.CardChangeItemEffectsBoundary(f.id), item...))
	require.Equal(t, card.CardChangeSpellEffectState{Spell: true, Effect: effect.NoSpellEffect()}, evolve(t, card.CardChangeSpellEffectBoundary(f.id), spell...))
	require.False(t, evolve(t, card.CardChangeItemEffectsBoundary(f.id), creature...).Item)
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

// 名簿は種類をまたいで 1 つなので、クリーチャーの名前はアイテムにも使えない。比べるのは正規化した名前
func TestDecideCardRegister_RejectsNameInUseAcrossKinds(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := f.registerCreature(t, "ドラゴン")
	name := cardtest.Name(t, " ドラゴン ")

	_, err := card.DecideCardRegisterItem(evolve(t, card.CardRegisterItemBoundary(other.id, name), history...), card.CardRegisterItemCommand{CardID: other.id, Name: name}, changedAt)

	require.ErrorIs(t, err, card.ErrCardNameAlreadyRegistered)
}

// 登録の境界は、発行した ID の性能・ライフサイクル・名前の持ち主のタグと名前のタグに書く。
// ほかのカードが手放した名前でも、手放したイベントまで数えた名前のタグの版で書く（同時に同じ名前を取ると衝突する）
func TestCardRegisterBoundary_WritesTheCardTagsAndTheNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := other.registerCreature(t, "ドラゴン")
	history = then(history, other.rename(t, "竜", history...))
	name := cardtest.Name(t, "ドラゴン")
	b := card.CardRegisterCreatureBoundary(f.id, name)

	condition := b.Condition(load(b, history...))

	require.False(t, evolve(t, b, history...).NameUsed)
	for tag, version := range map[domain.Tag]int64{
		card.CardSpecTag(f.id):      0,
		card.CardLifecycleTag(f.id): 0,
		card.CardNameTag(name):      2,
		card.CardNameOwnerTag(f.id): 0,
	} {
		require.Contains(t, condition.Write, tag)
		require.Equal(t, version, condition.Write[tag])
	}
	require.Empty(t, condition.Read)
}

// 登録が 2 回ある記録は壊れているので、読めない
func TestEvolveCard_RejectsRegisteredEventWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	registered := f.registerCreature(t, "ドラゴン")
	history := then(registered, registered)

	_, spec := card.CardChangeCostBoundary(f.id).Evolve(recordedEvents(history...))
	_, lifecycle := card.CardPublishBoundary(f.id).Evolve(recordedEvents(history...))

	require.ErrorIs(t, spec, card.ErrInvalidCardState)
	require.ErrorIs(t, lifecycle, card.ErrInvalidCardState)
}

// ほかのタグのイベントと一緒に読んでも、性能は性能のタグ、状態はライフサイクルのタグのイベントだけを当てる
func TestEvolveCard_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	history = then(history, decide(t, card.CardChangeCostBoundary(f.id), card.DecideCardChangeCost, card.CardChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, history...))

	cost, costErr := card.EvolveCardChangeCost(f.id, recordedEvents(history...))
	status, statusErr := card.EvolveCardPublish(f.id, recordedEvents(history...))

	require.NoError(t, costErr)
	require.NoError(t, statusErr)
	require.Equal(t, cardtest.Cost(t, 30), cost.Cost)
	require.Equal(t, card.StatusPublished, status.Status)
}

// 画面の revision と比べる位置は、境界が書くタグの最後のイベント（性能の変更は公開の位置で古くならず、公開も性能の変更で古くならない）
func TestCardBoundary_PositionIsTheLastEventOfTheTagItWrites(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, decide(t, card.CardChangeCostBoundary(f.id), card.DecideCardChangeCost, card.CardChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, history...))
	history = then(history, f.publish(t, history...))
	cost := card.CardChangeCostBoundary(f.id)
	publish := card.CardPublishBoundary(f.id)

	require.Equal(t, int64(3), cost.Position(load(cost, history...)))
	require.Equal(t, int64(4), publish.Position(load(publish, history...)))
	require.Equal(t, int64(2), cost.Condition(load(cost, history...)).Write[card.CardSpecTag(f.id)])
	require.Equal(t, int64(2), publish.Condition(load(publish, history...)).Write[card.CardLifecycleTag(f.id)])
}

func TestDecideCardPublish_EmitsPublishedEventFromDraftAndRetired(t *testing.T) {
	tests := []struct {
		name    string
		history func(t *testing.T, f fixture) []domain.Event
	}{
		{name: "draft", history: func(t *testing.T, f fixture) []domain.Event { return f.draft(t) }},
		{name: "retired", history: func(t *testing.T, f fixture) []domain.Event { return f.retired(t) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			history := tt.history(t, f)

			events := f.publish(t, history...)

			require.Equal(t, []domain.Event{&card.CardPublishedEvent{
				EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, PublishedByOperatorID: f.operatorID,
			}}, events)
			require.Equal(t, card.StatusPublished, f.status(t, then(history, events)...))
		})
	}
}

// 公開は性能を見ない（効果の無いスペルも公開できる。使えるかは選ぶときに確かめる。core#223）
func TestDecideCardPublish_PublishesSpellWithoutEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")

	events := f.publish(t, history...)

	require.Equal(t, card.StatusPublished, f.status(t, then(history, events)...))
}

func TestDecideCardRetire_EmitsRetiredEventFromPublished(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)

	events := f.retire(t, history...)

	require.Equal(t, []domain.Event{&card.CardRetiredEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, RetiredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, card.StatusRetired, f.status(t, then(history, events)...))
}

// 変わらない操作は、イベントを作らない（版を進めず、画面の revision を古くしないため）
func TestDecideCardStatus_EmitsNothingWhenStatusIsUnchanged(t *testing.T) {
	f := newFixture(t)

	published := f.publish(t, f.published(t)...)
	retired := f.retire(t, f.retired(t)...)

	require.Empty(t, published)
	require.Empty(t, retired)
}

func TestDecideCardRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := card.DecideCardRetire(evolve(t, card.CardRetireBoundary(f.id), f.draft(t)...), card.CardRetireCommand{CardID: f.id}, changedAt)

	require.ErrorIs(t, err, card.ErrInvalidStatusTransition)
}

func TestEvolveCard_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)

	_, publish := card.CardPublishBoundary(f.id).Evolve(nil)
	_, retire := card.CardRetireBoundary(f.id).Evolve(nil)
	_, cost := card.CardChangeCostBoundary(f.id).Evolve(nil)
	_, elements := card.CardChangeCreatureElementsBoundary(f.id).Evolve(nil)
	_, rename := card.CardRenameBoundary(f.id, cardtest.Name(t, "剣")).Evolve(nil)

	require.ErrorIs(t, publish, card.ErrCardNotFound)
	require.ErrorIs(t, retire, card.ErrCardNotFound)
	require.ErrorIs(t, cost, card.ErrCardNotFound)
	require.ErrorIs(t, elements, card.ErrCardNotFound)
	require.ErrorIs(t, rename, card.ErrCardNotFound)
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

// 片方の値だけ変わるときも、変わらない側の値を含めて 1 つのイベントにする
func TestDecideCardChangeCreatureStats_EmitsEventWhenOnlyOneValueChanges(t *testing.T) {
	f := newFixture(t)

	events := decide(t, card.CardChangeCreatureStatsBoundary(f.id), card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{CardID: f.id, Attack: card.DefaultAttack, HitPoints: cardtest.HitPoints(t, 11)}, f.draft(t)...)

	require.Len(t, events, 1)
	require.Equal(t, card.DefaultAttack, events[0].(*card.CardCreatureStatsChangedEvent).Attack)
	require.Equal(t, cardtest.HitPoints(t, 11), events[0].(*card.CardCreatureStatsChangedEvent).HitPoints)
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

// 効果のあるスペルを効果なしに戻せる（性能の判断はライフサイクルの状態によらない。core#223）
func TestDecideCardChangeSpellEffect_RemovesTheEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")
	history = then(history, decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 1)}, history...))

	events := decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: effect.NoSpellEffect()}, history...)

	require.Len(t, events, 1)
	require.True(t, evolve(t, card.CardChangeSpellEffectBoundary(f.id), then(history, events)...).Effect.Equal(effect.NoSpellEffect()))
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

func TestDecideCardChangeCreatureEffects_RejectsEffectsNotAllowedForCreatures(t *testing.T) {
	f := newFixture(t)
	state := evolve(t, card.CardChangeCreatureEffectsBoundary(f.id), f.draft(t)...)

	for _, notAllowed := range []effect.Effect{effecttest.AttackMultiplier(t, 150), effect.NewNullifyOpponentTerrainEffect()} {
		_, err := card.DecideCardChangeCreatureEffects(state, card.CardChangeCreatureEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, notAllowed)}, changedAt)

		require.ErrorIs(t, err, card.ErrCreatureEffectNotAllowed)
	}
}

// 先に攻撃すると後に攻撃するは一緒に持てない（2026-11-11 オーナー。core#158）。ほかの種類は重ねて持てる（アイテムと同じ）
func TestDecideCardChangeCreatureEffects_RejectsStrikeFirstWithStrikeLastButAllowsTheSameKindTwice(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	_, err := card.DecideCardChangeCreatureEffects(evolve(t, card.CardChangeCreatureEffectsBoundary(f.id), history...), card.CardChangeCreatureEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effect.NewStrikeFirstEffect(), effect.NewStrikeLastEffect())}, changedAt)
	require.ErrorIs(t, err, card.ErrCreatureEffectsConflicted)

	twice := effecttest.Effects(t, effecttest.NullifyReceivedDamage(t, "fire"), effecttest.NullifyReceivedDamage(t, "water"))
	events := decide(t, card.CardChangeCreatureEffectsBoundary(f.id), card.DecideCardChangeCreatureEffects, card.CardChangeCreatureEffectsCommand{CardID: f.id, Effects: twice}, history...)
	require.Len(t, events, 1)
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

func TestDecideCardChangeSpellEffect_EmitsEventAndMakesTheEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")

	events := decide(t, card.CardChangeSpellEffectBoundary(f.id), card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID}, history...)

	require.Equal(t, []domain.Event{&card.CardSpellEffectChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID,
	}}, events)
	require.True(t, evolve(t, card.CardChangeSpellEffectBoundary(f.id), then(history, events)...).Effect.Equal(drawCards(t, 2)))
}

// 名前の重なりは正規化した名前で比べる（全角・半角や前後の空白だけが違う名前を別にしない）
func TestCardNameTag_UsesNormalizedName(t *testing.T) {
	full := card.CardNameTag(cardtest.Name(t, "ＡＢＣ"))
	half := card.CardNameTag(cardtest.Name(t, " abc "))

	require.Equal(t, half, full)
}

// 名前を変えると、前の名前は手放され、ほかのカードの登録から使える
func TestDecideCardRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "竜", history...)

	require.Equal(t, []domain.Event{&card.CardNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	f.other(t, 21).registerItem(t, "ドラゴン", then(history, events)...)
}

// 名前の変更は、前の名前・新しい名前・カードのタグを書く（前の名前のタグで手放したことを、新しい名前のタグで使ったことを残す）
func TestCardNameChangedEvent_TagsBothNamesAndTheCard(t *testing.T) {
	f := newFixture(t)
	event := &card.CardNameChangedEvent{PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id}

	require.Equal(t, []domain.Tag{card.CardNameTag(cardtest.Name(t, "ドラゴン")), card.CardNameTag(cardtest.Name(t, "竜")), card.CardNameOwnerTag(f.id)}, event.Tags())
}

func TestDecideCardRename_RejectsNameUsedByAnotherCard(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 21).registerItem(t, "剣", history...))
	name := cardtest.Name(t, " 剣 ")

	_, err := card.DecideCardRename(evolve(t, card.CardRenameBoundary(f.id, name), history...), card.CardRenameCommand{CardID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, card.ErrCardNameAlreadyRegistered)
}

// 比べ方をそろえると同じでも、書き方が違えば変える（使っているのは自分なので重なりにしない）。名前のタグは 1 つにまとまる
func TestDecideCardRename_AcceptsAnotherNotationOfItsOwnName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "ABC", f.registerCreature(t, "ＡＢＣ")...)

	require.Len(t, events, 1)
	require.Equal(t, []domain.Tag{card.CardNameTag(cardtest.Name(t, "ABC")), card.CardNameOwnerTag(f.id)}, events[0].Tags())
}

func TestDecideCardRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "ドラゴン", f.draft(t)...)

	require.Empty(t, events)
}

// 位置は対象のカードの最後の名前のイベントのもの（ほかのカードの名前の変更で、画面の revision を古くしない）。
// 書く版は、読む前に分からない今の名前のタグも、カードがその名前を得たイベントから取る
// （ほかのカードが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）
func TestCardRenameBoundary_TakesThePositionOfTheCardAndTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := f.draft(t)
	history = then(history, other.registerItem(t, "剣", history...))
	history = then(history, f.rename(t, "竜", history...))
	history = then(history, other.rename(t, "ドラゴン", history...))
	history = then(history, f.rename(t, "炎竜", history...))
	b := card.CardRenameBoundary(other.id, cardtest.Name(t, "槍"))

	loaded := load(b, history...)

	require.Equal(t, cardtest.Name(t, "ドラゴン"), evolve(t, b, history...).Current)
	require.Equal(t, int64(6), b.Position(loaded))
	require.Equal(t, domain.Versions{
		card.CardNameOwnerTag(other.id):            2,
		card.CardNameTag(cardtest.Name(t, "槍")):    0,
		card.CardNameTag(cardtest.Name(t, "剣")):    2,
		card.CardNameTag(cardtest.Name(t, "ドラゴン")): 3,
	}, b.Condition(loaded).Write)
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

func drawCards(t *testing.T, count int) effect.SpellEffect {
	t.Helper()
	value, err := effect.NewDrawCount(count)
	require.NoError(t, err)
	return effect.NewDrawCardsSpellEffect(value)
}
