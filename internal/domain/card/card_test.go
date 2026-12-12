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

func TestDecideCardRegister_EmitsRegisteredEventWithDefaults(t *testing.T) {
	f := newFixture(t)

	_, creature := f.registerCreature(t)
	_, item := f.registerItem(t)
	_, spell := f.registerSpell(t)

	require.Equal(t, &card.CardCreatureRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity,
		Elements: card.DefaultCreatureElements(), Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints,
		ItemRestrictions: card.DefaultItemRestrictions(), PlacementRestrictions: card.DefaultPlacementRestrictions(), Effects: effect.DefaultEffects(),
		RegisteredByOperatorID: f.operatorID,
	}, creature)
	require.Equal(t, &card.CardItemRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Category: card.DefaultItemCategory, Effects: effect.DefaultEffects(),
		RegisteredByOperatorID: f.operatorID,
	}, item)
	require.Equal(t, &card.CardSpellRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), CardID: f.id, PublicID: publicID,
		Cost: card.DefaultCost, Rarity: card.DefaultRarity, Effect: effect.NoSpellEffect(),
		RegisteredByOperatorID: f.operatorID,
	}, spell)
}

func TestEvolveCard_RegisteredEventMakesDraftCardOfTheKind(t *testing.T) {
	f := newFixture(t)

	creature, _ := f.registerCreature(t)
	item, _ := f.registerItem(t)
	spell, _ := f.registerSpell(t)

	versions := domain.Versions{card.CardSpecTag(f.id): 1}
	var spec card.Spec = card.CreatureSpec{
		Elements: card.DefaultCreatureElements(), Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints,
		ItemRestrictions: card.DefaultItemRestrictions(), PlacementRestrictions: card.DefaultPlacementRestrictions(), Effects: effect.DefaultEffects(),
	}
	require.Equal(t, card.Card{
		ID: f.id, PublicID: publicID, Cost: card.DefaultCost, Rarity: card.DefaultRarity,
		Spec: spec, Versions: versions, Position: 1,
	}, creature)
	require.Equal(t, card.ItemSpec{Category: card.DefaultItemCategory, Effects: effect.DefaultEffects()}, cardOf(t, item).Spec)
	require.Equal(t, card.SpellSpec{Effect: effect.NoSpellEffect()}, cardOf(t, spell).Spec)
}

func TestDecideCardRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerCreature(t)

	_, creature := card.DecideCardRegisterCreature(registered, card.CardRegisterCreatureCommand{PublicID: publicID}, changedAt)
	_, item := card.DecideCardRegisterItem(registered, card.CardRegisterItemCommand{PublicID: publicID}, changedAt)
	_, spell := card.DecideCardRegisterSpell(registered, card.CardRegisterSpellCommand{PublicID: publicID}, changedAt)

	require.ErrorIs(t, creature, card.ErrInvalidCardState)
	require.ErrorIs(t, item, card.ErrInvalidCardState)
	require.ErrorIs(t, spell, card.ErrInvalidCardState)
}

// 登録が 2 回ある記録は壊れているので、読めない
func TestEvolveCard_RejectsRegisteredEventWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	registered, event := f.registerCreature(t)

	_, err := card.EvolveCard(registered, recordedEvents(registered.GetVersions(), 2, event))

	require.ErrorIs(t, err, card.ErrInvalidCardState)
}

// 名前の名簿・ライフサイクルの状態と一緒に Load しても、性能のタグを持たないイベントは当てない
func TestEvolveCard_SkipsEventsWithoutTheSpecTag(t *testing.T) {
	f := newFixture(t)
	registered := f.registerCreatureEvents(t)
	named, err := card.DecideCardNameRegister(card.CardNameState{}, card.CardNameRegisterCommand{CardID: f.id, Name: cardtest.Name(t, "剣")}, registeredAt)
	require.NoError(t, err)
	published, err := card.DecideCardPublish(lifecycleOf(t, f.id, registered), card.CardPublishCommand{}, changedAt)
	require.NoError(t, err)

	state, err := card.EvolveCard(card.CardSpecInitialState(f.id), recordedEvents(domain.Versions{}, 1, slices.Concat(registered, named, published)...))

	require.NoError(t, err)
	require.Equal(t, domain.Versions{card.CardSpecTag(f.id): 1}, state.GetVersions())
	require.Equal(t, int64(1), cardOf(t, state).Position)
}

// 性能の変更・名前と一緒に Load しても、ライフサイクルの状態のタグを持つイベントだけを当てる
func TestEvolveCardLifecycle_AppliesOnlyEventsWithTheLifecycleTag(t *testing.T) {
	f := newFixture(t)
	registered := f.registerCreatureEvents(t)
	costChanged, err := card.DecideCardChangeCost(specOf(t, f.id, registered), card.CardChangeCostCommand{Cost: cardtest.Cost(t, 30)}, changedAt)
	require.NoError(t, err)
	published, err := card.DecideCardPublish(lifecycleOf(t, f.id, registered), card.CardPublishCommand{}, changedAt)
	require.NoError(t, err)
	named := registerName(t, f.id, "剣")

	state, err := card.EvolveCardLifecycle(card.CardLifecycleInitialState(f.id), recordedEvents(domain.Versions{}, 1, slices.Concat(registered, published, costChanged, named)...))

	require.NoError(t, err)
	versions := domain.Versions{card.CardLifecycleTag(f.id): 2}
	require.Equal(t, card.CardLifecycle{ID: f.id, Status: card.StatusPublished, Versions: versions, Position: 2}, state)
}

// 版はタグごとにイベントを数え、位置は最後に当てたイベントのもの（1 回の保存で 2 つのイベントを書いても、版は 2 つ進む）
func TestEvolveCard_TakesVersionAndPositionOfTheLastAppliedEvent(t *testing.T) {
	f := newFixture(t)
	initial := card.CardSpecInitialState(f.id)
	registered, err := card.DecideCardRegisterItem(card.CardInitialState(f.id), card.CardRegisterItemCommand{PublicID: publicID}, registeredAt)
	require.NoError(t, err)
	state, err := card.EvolveCard(initial, recordedEvents(initial.GetVersions(), 10, registered...))
	require.NoError(t, err)
	costChanged, err := card.DecideCardChangeCost(state, card.CardChangeCostCommand{Cost: cardtest.Cost(t, 30)}, changedAt)
	require.NoError(t, err)
	rarityChanged, err := card.DecideCardChangeRarity(state, card.CardChangeRarityCommand{Rarity: card.RarityRare}, changedAt)
	require.NoError(t, err)

	next, err := card.EvolveCard(state, recordedEvents(state.GetVersions(), 20, append(costChanged, rarityChanged...)...))

	require.NoError(t, err)
	require.Equal(t, domain.Versions{card.CardSpecTag(f.id): 3}, next.GetVersions())
	require.Equal(t, int64(21), cardOf(t, next).Position)
}

func TestDecideCardPublish_EmitsPublishedEventFromDraftAndRetired(t *testing.T) {
	tests := []struct {
		name  string
		state func(t *testing.T, f fixture) card.CardState
	}{
		{name: "draft", state: func(t *testing.T, f fixture) card.CardState { return f.draftLifecycle(t) }},
		{name: "retired", state: func(t *testing.T, f fixture) card.CardState { return f.retiredLifecycle(t) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)

			state, events := apply(t, tt.state(t, f), card.DecideCardPublish, card.CardPublishCommand{PublishedByOperatorID: f.operatorID})

			require.Equal(t, []domain.Event{&card.CardPublishedEvent{
				EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, PublishedByOperatorID: f.operatorID,
			}}, events)
			require.Equal(t, card.StatusPublished, lifecycleStatusOf(t, state))
		})
	}
}

// 公開は性能を見ない（効果の無いスペルも公開できる。使えるかは選ぶときに確かめる。core#223）
func TestDecideCardPublish_PublishesSpellWithoutEffect(t *testing.T) {
	f := newFixture(t)
	events, err := card.DecideCardRegisterSpell(card.CardInitialState(f.id), card.CardRegisterSpellCommand{PublicID: publicID}, registeredAt)
	require.NoError(t, err)

	published := f.publish(t, lifecycleOf(t, f.id, events))

	require.Equal(t, card.StatusPublished, lifecycleStatusOf(t, published))
}

func TestDecideCardRetire_EmitsRetiredEventFromPublished(t *testing.T) {
	f := newFixture(t)

	state, events := apply(t, f.publishedLifecycle(t), card.DecideCardRetire, card.CardRetireCommand{RetiredByOperatorID: f.operatorID})

	require.Equal(t, []domain.Event{&card.CardRetiredEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, RetiredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, card.StatusRetired, lifecycleStatusOf(t, state))
}

// 変わらない操作は、イベントを作らない（版を進めず、画面の revision を古くしないため）
func TestDecideCardStatus_EmitsNothingWhenStatusIsUnchanged(t *testing.T) {
	f := newFixture(t)

	published, err := card.DecideCardPublish(f.publishedLifecycle(t), card.CardPublishCommand{}, changedAt)
	require.NoError(t, err)
	retired, err := card.DecideCardRetire(f.retiredLifecycle(t), card.CardRetireCommand{}, changedAt)
	require.NoError(t, err)

	require.Empty(t, published)
	require.Empty(t, retired)
}

func TestDecideCardRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := card.DecideCardRetire(f.draftLifecycle(t), card.CardRetireCommand{}, changedAt)

	require.ErrorIs(t, err, card.ErrInvalidStatusTransition)
}

// 境界を取り違えた（性能の状態で公開する・ライフサイクルの状態で性能を変える）のはコードの誤り
func TestDecideCard_RejectsStateOfTheOtherBoundary(t *testing.T) {
	f := newFixture(t)
	spec, _ := f.registerCreature(t)

	_, publish := card.DecideCardPublish(spec, card.CardPublishCommand{}, changedAt)
	_, cost := card.DecideCardChangeCost(f.draftLifecycle(t), card.CardChangeCostCommand{Cost: cardtest.Cost(t, 30)}, changedAt)

	require.ErrorIs(t, publish, card.ErrInvalidCardState)
	require.ErrorIs(t, cost, card.ErrInvalidCardState)
}

func TestDecideCard_RejectsOperationsBeforeRegistered(t *testing.T) {
	initial := card.CardInitialState(cardtest.ID(t, 20))

	_, publish := card.DecideCardPublish(initial, card.CardPublishCommand{}, changedAt)
	_, retire := card.DecideCardRetire(initial, card.CardRetireCommand{}, changedAt)
	_, cost := card.DecideCardChangeCost(initial, card.CardChangeCostCommand{}, changedAt)
	_, elements := card.DecideCardChangeCreatureElements(initial, card.CardChangeCreatureElementsCommand{}, changedAt)

	require.ErrorIs(t, publish, card.ErrInvalidCardState)
	require.ErrorIs(t, retire, card.ErrInvalidCardState)
	require.ErrorIs(t, cost, card.ErrInvalidCardState)
	require.ErrorIs(t, elements, card.ErrInvalidCardState)
}

func TestDecideCardChange_CostAndRarityOfEveryKind(t *testing.T) {
	f := newFixture(t)
	creature, _ := f.registerCreature(t)
	item, _ := f.registerItem(t)
	spell, _ := f.registerSpell(t)

	for _, registered := range []card.CardState{creature, item, spell} {
		afterCost, costEvents := apply(t, registered, card.DecideCardChangeCost, card.CardChangeCostCommand{Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID})
		afterRarity, rarityEvents := apply(t, afterCost, card.DecideCardChangeRarity, card.CardChangeRarityCommand{Rarity: card.RarityRare, ChangedByOperatorID: f.operatorID})

		require.Equal(t, []domain.Event{&card.CardCostChangedEvent{
			EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID,
		}}, costEvents)
		require.Equal(t, []domain.Event{&card.CardRarityChangedEvent{
			EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Rarity: card.RarityRare, ChangedByOperatorID: f.operatorID,
		}}, rarityEvents)
		require.Equal(t, cardtest.Cost(t, 30), cardOf(t, afterRarity).Cost)
		require.Equal(t, card.RarityRare, cardOf(t, afterRarity).Rarity)
		require.Equal(t, cardOf(t, registered).Spec, cardOf(t, afterRarity).Spec)
	}
}

func TestDecideCardChange_CreatureSpec(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerCreature(t)
	effects := effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 70), effecttest.NullifyReceivedDamage(t, "fire"), effect.NewForbidInvasionEffect())

	state, _ := apply(t, registered, card.DecideCardChangeCreatureElements, card.CardChangeCreatureElementsCommand{Elements: cardtest.CreatureElements(t, "water", "fire")})
	state, _ = apply(t, state, card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{Attack: cardtest.Attack(t, 0), HitPoints: cardtest.HitPoints(t, 60)})
	state, _ = apply(t, state, card.DecideCardChangeCreatureItemRestrictions, card.CardChangeCreatureItemRestrictionsCommand{ItemRestrictions: cardtest.ItemRestrictions(t, "scroll")})
	state, _ = apply(t, state, card.DecideCardChangeCreaturePlacementRestrictions, card.CardChangeCreaturePlacementRestrictionsCommand{PlacementRestrictions: cardtest.PlacementRestrictions(t, "water")})
	state, _ = apply(t, state, card.DecideCardChangeCreatureEffects, card.CardChangeCreatureEffectsCommand{Effects: effects})

	require.Equal(t, card.CreatureSpec{
		Elements: cardtest.CreatureElements(t, "fire", "water"), Attack: cardtest.Attack(t, 0), HitPoints: cardtest.HitPoints(t, 60),
		ItemRestrictions: cardtest.ItemRestrictions(t, "scroll"), PlacementRestrictions: cardtest.PlacementRestrictions(t, "water"), Effects: effects,
	}, cardOf(t, state).Spec)
}

// 片方の値だけ変わるときも、変わらない側の値を含めて 1 つのイベントにする
func TestDecideCardChangeCreatureStats_EmitsEventWhenOnlyOneValueChanges(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerCreature(t)

	_, events := apply(t, registered, card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{Attack: card.DefaultAttack, HitPoints: cardtest.HitPoints(t, 11)})

	require.Len(t, events, 1)
	require.Equal(t, card.DefaultAttack, events[0].(*card.CardCreatureStatsChangedEvent).Attack)
	require.Equal(t, cardtest.HitPoints(t, 11), events[0].(*card.CardCreatureStatsChangedEvent).HitPoints)
}

// 同じ値への変更は、イベントを作らない（版を進めず、画面の revision を古くしないため）
func TestDecideCardChange_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	creature, _ := f.registerCreature(t)
	item, _ := f.registerItem(t)
	spell, _ := f.registerSpell(t)

	results := [][]domain.Event{}
	for _, decide := range []func() ([]domain.Event, error){
		func() ([]domain.Event, error) {
			return card.DecideCardChangeCost(creature, card.CardChangeCostCommand{Cost: card.DefaultCost}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeRarity(item, card.CardChangeRarityCommand{Rarity: card.DefaultRarity}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeCreatureElements(creature, card.CardChangeCreatureElementsCommand{Elements: card.DefaultCreatureElements()}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeCreatureStats(creature, card.CardChangeCreatureStatsCommand{Attack: card.DefaultAttack, HitPoints: card.DefaultHitPoints}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeCreatureItemRestrictions(creature, card.CardChangeCreatureItemRestrictionsCommand{ItemRestrictions: card.DefaultItemRestrictions()}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeCreaturePlacementRestrictions(creature, card.CardChangeCreaturePlacementRestrictionsCommand{PlacementRestrictions: card.DefaultPlacementRestrictions()}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeCreatureEffects(creature, card.CardChangeCreatureEffectsCommand{Effects: effect.DefaultEffects()}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeItemCategory(item, card.CardChangeItemCategoryCommand{Category: card.DefaultItemCategory}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeItemEffects(item, card.CardChangeItemEffectsCommand{Effects: effect.DefaultEffects()}, changedAt)
		},
		func() ([]domain.Event, error) {
			return card.DecideCardChangeSpellEffect(spell, card.CardChangeSpellEffectCommand{Effect: effect.NoSpellEffect()}, changedAt)
		},
	} {
		events, err := decide()
		require.NoError(t, err)
		results = append(results, events)
	}

	for _, events := range results {
		require.Empty(t, events)
	}
}

// 効果のあるスペルを効果なしに戻せる（性能の判断はライフサイクルの状態によらない。core#223）
func TestDecideCardChangeSpellEffect_RemovesTheEffect(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerSpell(t)
	withEffect, _ := apply(t, registered, card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{Effect: drawCards(t, 1)})

	removed, events := apply(t, withEffect, card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{Effect: effect.NoSpellEffect()})

	require.Len(t, events, 1)
	require.Equal(t, card.SpellSpec{Effect: effect.NoSpellEffect()}, cardOf(t, removed).Spec)
}

// 種類だけの操作を違う種類のカードにすると、種類の誤りにする（application 層が見つからない扱いにするため）
func TestDecideCardChange_RejectsOtherKind(t *testing.T) {
	f := newFixture(t)
	item, _ := f.registerItem(t)
	spell, _ := f.registerSpell(t)
	creature, _ := f.registerCreature(t)

	_, notCreature := card.DecideCardChangeCreatureStats(item, card.CardChangeCreatureStatsCommand{Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50)}, changedAt)
	_, notItem := card.DecideCardChangeItemCategory(spell, card.CardChangeItemCategoryCommand{Category: card.ItemCategoryArmor}, changedAt)
	_, notSpell := card.DecideCardChangeSpellEffect(creature, card.CardChangeSpellEffectCommand{Effect: drawCards(t, 1)}, changedAt)

	require.ErrorIs(t, notCreature, card.ErrNotCreature)
	require.ErrorIs(t, notItem, card.ErrNotItem)
	require.ErrorIs(t, notSpell, card.ErrNotSpell)
}

func TestDecideCardChangeCreatureEffects_RejectsEffectsNotAllowedForCreatures(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerCreature(t)

	for _, notAllowed := range []effect.Effect{effecttest.AttackMultiplier(t, 150), effect.NewNullifyOpponentTerrainEffect()} {
		_, err := card.DecideCardChangeCreatureEffects(registered, card.CardChangeCreatureEffectsCommand{Effects: effecttest.Effects(t, notAllowed)}, changedAt)

		require.ErrorIs(t, err, card.ErrCreatureEffectNotAllowed)
	}
}

// 先に攻撃すると後に攻撃するは一緒に持てない（2026-11-11 オーナー。core#158）。ほかの種類は重ねて持てる（アイテムと同じ）
func TestDecideCardChangeCreatureEffects_RejectsStrikeFirstWithStrikeLastButAllowsTheSameKindTwice(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerCreature(t)

	_, err := card.DecideCardChangeCreatureEffects(registered, card.CardChangeCreatureEffectsCommand{Effects: effecttest.Effects(t, effect.NewStrikeFirstEffect(), effect.NewStrikeLastEffect())}, changedAt)
	require.ErrorIs(t, err, card.ErrCreatureEffectsConflicted)

	twice := effecttest.Effects(t, effecttest.NullifyReceivedDamage(t, "fire"), effecttest.NullifyReceivedDamage(t, "water"))
	_, events := apply(t, registered, card.DecideCardChangeCreatureEffects, card.CardChangeCreatureEffectsCommand{Effects: twice})
	require.Len(t, events, 1)
}

func TestDecideCardChange_ItemSpec(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerItem(t)
	effects := effecttest.Effects(t, effecttest.HitPointsModifier(20))

	state, _ := apply(t, registered, card.DecideCardChangeItemCategory, card.CardChangeItemCategoryCommand{Category: card.ItemCategoryArmor})
	state, _ = apply(t, state, card.DecideCardChangeItemEffects, card.CardChangeItemEffectsCommand{Effects: effects})

	require.Equal(t, card.ItemSpec{Category: card.ItemCategoryArmor, Effects: effects}, cardOf(t, state).Spec)
}

// 分類で持てない効果に変える・今の効果を持てない分類に変えるのは、どちらも止める
func TestDecideCardChange_RejectsItemEffectsNotAllowedInTheCategory(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerItem(t)
	weapon, _ := apply(t, registered, card.DecideCardChangeItemEffects, card.CardChangeItemEffectsCommand{Effects: effecttest.Effects(t, effecttest.AttackModifier(10))})

	_, effectsErr := card.DecideCardChangeItemEffects(registered, card.CardChangeItemEffectsCommand{Effects: effecttest.Effects(t, effecttest.HitPointsModifier(10))}, changedAt)
	_, categoryErr := card.DecideCardChangeItemCategory(weapon, card.CardChangeItemCategoryCommand{Category: card.ItemCategoryArmor}, changedAt)

	require.ErrorIs(t, effectsErr, card.ErrItemEffectNotAllowed)
	require.ErrorIs(t, categoryErr, card.ErrItemEffectNotAllowed)
}

func TestDecideCardChangeSpellEffect_EmitsEventAndMakesTheEffect(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.registerSpell(t)

	state, events := apply(t, registered, card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID})

	require.Equal(t, []domain.Event{&card.CardSpellEffectChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID,
	}}, events)
	require.True(t, cardOf(t, state).Spec.(card.SpellSpec).Effect.Equal(drawCards(t, 2)))
}

// 名前の重なりは正規化した名前で比べる（全角・半角や前後の空白だけが違う名前を別にしない）
func TestCardNameTag_UsesNormalizedName(t *testing.T) {
	full := card.CardNameTag(cardtest.Name(t, "ＡＢＣ"))
	half := card.CardNameTag(cardtest.Name(t, " abc "))

	require.Equal(t, half, full)
}

// 名簿は種類をまたいで 1 つなので、クリーチャーの名前はアイテムにも使えない
func TestDecideCardNameRegister_RejectsNameInUseAcrossKinds(t *testing.T) {
	f := newFixture(t)
	other := cardtest.ID(t, 21)
	state := nameState(t, other, " ドラゴン ", registerName(t, f.id, "ドラゴン")...)

	_, err := card.DecideCardNameRegister(state, card.CardNameRegisterCommand{CardID: other, Name: cardtest.Name(t, " ドラゴン ")}, changedAt)

	require.ErrorIs(t, err, card.ErrCardNameAlreadyRegistered)
	require.Equal(t, f.id, state.User)
}

// 名前を変えると、前の名前は手放され、前の名前のタグだけを読むほかのカードの登録からも使える
func TestDecideCardNameChange_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	registered := registerName(t, f.id, "ドラゴン")

	events, err := card.DecideCardNameChange(nameState(t, f.id, "竜", registered...), card.CardNameChangeCommand{CardID: f.id, Name: cardtest.Name(t, "竜"), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&card.CardNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	other := cardtest.ID(t, 21)
	_, reuseErr := card.DecideCardNameRegister(nameState(t, other, "ドラゴン", append(registered, events...)...), card.CardNameRegisterCommand{CardID: other, Name: cardtest.Name(t, "ドラゴン")}, changedAt)
	require.NoError(t, reuseErr)
}

// 名前の変更は、前の名前・新しい名前・カードのタグを書く（前の名前のタグで手放したことを、新しい名前のタグで使ったことを残す）
func TestCardNameChangedEvent_TagsBothNamesAndTheCard(t *testing.T) {
	f := newFixture(t)
	event := &card.CardNameChangedEvent{PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id}

	require.Equal(t, []domain.Tag{card.CardNameTag(cardtest.Name(t, "ドラゴン")), card.CardNameTag(cardtest.Name(t, "竜")), card.CardNameOwnerTag(f.id)}, event.Tags())
}

func TestDecideCardNameChange_RejectsNameUsedByAnotherCard(t *testing.T) {
	f := newFixture(t)
	history := append(registerName(t, f.id, "ドラゴン"), registerName(t, cardtest.ID(t, 21), "剣")...)
	state := nameState(t, f.id, " 剣 ", history...)

	_, err := card.DecideCardNameChange(state, card.CardNameChangeCommand{CardID: f.id, Name: cardtest.Name(t, " 剣 "), ChangedByOperatorID: f.operatorID}, changedAt)

	require.ErrorIs(t, err, card.ErrCardNameAlreadyRegistered)
}

// 比べ方をそろえると同じでも、書き方が違えば変える（使っているのは自分なので重なりにしない）。名前のタグは 1 つにまとまる
func TestDecideCardNameChange_AcceptsAnotherNotationOfItsOwnName(t *testing.T) {
	f := newFixture(t)
	state := nameState(t, f.id, "ABC", registerName(t, f.id, "ＡＢＣ")...)

	events, err := card.DecideCardNameChange(state, card.CardNameChangeCommand{CardID: f.id, Name: cardtest.Name(t, "ABC"), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, []domain.Tag{card.CardNameTag(cardtest.Name(t, "ABC")), card.CardNameOwnerTag(f.id)}, events[0].Tags())
}

func TestDecideCardNameChange_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)
	state := nameState(t, f.id, "ドラゴン", registerName(t, f.id, "ドラゴン")...)

	events, err := card.DecideCardNameChange(state, card.CardNameChangeCommand{CardID: f.id, Name: cardtest.Name(t, "ドラゴン"), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideCardNameChange_RejectsCardNotInTheRoster(t *testing.T) {
	f := newFixture(t)
	other := cardtest.ID(t, 21)
	state := nameState(t, other, "剣", registerName(t, f.id, "ドラゴン")...)

	_, err := card.DecideCardNameChange(state, card.CardNameChangeCommand{CardID: other, Name: cardtest.Name(t, "剣"), ChangedByOperatorID: f.operatorID}, changedAt)

	require.ErrorIs(t, err, card.ErrCardNotFound)
}

// 位置は読んだカードの最後の名前のイベントのもの。今の名前のタグの版は、そのタグで読まなくても、カードがその名前を得たイベントから取る
// （ほかのカードが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）
func TestEvolveCardName_TakesThePositionOfTheCardAndTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := cardtest.ID(t, 21)
	history := append(registerName(t, f.id, "ドラゴン"), registerName(t, other, "剣")...)
	history = append(history, renameName(t, f.id, "竜", history...)...)
	history = append(history, renameName(t, other, "ドラゴン", history...)...)

	state := nameState(t, other, "槍", history...)

	require.Equal(t, cardtest.Name(t, "ドラゴン"), state.Current)
	require.Equal(t, int64(4), state.Position)
	require.Equal(t, domain.Versions{
		card.CardNameOwnerTag(other):               2,
		card.CardNameTag(cardtest.Name(t, "槍")):    0,
		card.CardNameTag(cardtest.Name(t, "ドラゴン")): 3,
	}, state.Versions)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestCardEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	_, creatureRegistered := f.registerCreature(t)
	_, itemRegistered := f.registerItem(t)
	_, spellRegistered := f.registerSpell(t)
	creature, _ := f.registerCreature(t)
	item, _ := f.registerItem(t)
	spell, _ := f.registerSpell(t)
	effects := effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 70), effecttest.NullifyReceivedDamage(t, "fire"), effect.NewForbidInvasionEffect())
	events := []domain.Event{creatureRegistered, itemRegistered, spellRegistered}
	collect := func(_ card.CardState, emitted []domain.Event) {
		require.Len(t, emitted, 1)
		events = append(events, emitted...)
	}
	collect(apply(t, f.draftLifecycle(t), card.DecideCardPublish, card.CardPublishCommand{PublishedByOperatorID: f.operatorID}))
	collect(apply(t, f.publishedLifecycle(t), card.DecideCardRetire, card.CardRetireCommand{RetiredByOperatorID: f.operatorID}))
	collect(apply(t, creature, card.DecideCardChangeCost, card.CardChangeCostCommand{Cost: cardtest.Cost(t, 30), ChangedByOperatorID: f.operatorID}))
	collect(apply(t, creature, card.DecideCardChangeRarity, card.CardChangeRarityCommand{Rarity: card.RarityStrange, ChangedByOperatorID: f.operatorID}))
	collect(apply(t, creature, card.DecideCardChangeCreatureElements, card.CardChangeCreatureElementsCommand{Elements: cardtest.CreatureElements(t, "wind", "fire"), ChangedByOperatorID: f.operatorID}))
	collect(apply(t, creature, card.DecideCardChangeCreatureStats, card.CardChangeCreatureStatsCommand{Attack: cardtest.Attack(t, 30), HitPoints: cardtest.HitPoints(t, 50), ChangedByOperatorID: f.operatorID}))
	collect(apply(t, creature, card.DecideCardChangeCreatureItemRestrictions, card.CardChangeCreatureItemRestrictionsCommand{ItemRestrictions: cardtest.ItemRestrictions(t, "armor", "scroll"), ChangedByOperatorID: f.operatorID}))
	collect(apply(t, creature, card.DecideCardChangeCreaturePlacementRestrictions, card.CardChangeCreaturePlacementRestrictionsCommand{PlacementRestrictions: cardtest.PlacementRestrictions(t, "fire", "wind"), ChangedByOperatorID: f.operatorID}))
	collect(apply(t, creature, card.DecideCardChangeCreatureEffects, card.CardChangeCreatureEffectsCommand{Effects: effects, ChangedByOperatorID: f.operatorID}))
	collect(apply(t, item, card.DecideCardChangeItemCategory, card.CardChangeItemCategoryCommand{Category: card.ItemCategoryScroll, ChangedByOperatorID: f.operatorID}))
	collect(apply(t, item, card.DecideCardChangeItemEffects, card.CardChangeItemEffectsCommand{Effects: effecttest.Effects(t, effecttest.AttackMultiplier(t, 150, "water")), ChangedByOperatorID: f.operatorID}))
	collect(apply(t, spell, card.DecideCardChangeSpellEffect, card.CardChangeSpellEffectCommand{Effect: drawCards(t, 2), ChangedByOperatorID: f.operatorID}))
	named := registerName(t, f.id, "ドラゴン")
	events = append(events, named...)
	events = append(events, renameName(t, f.id, "竜", named...)...)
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
