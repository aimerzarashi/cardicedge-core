package card_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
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
