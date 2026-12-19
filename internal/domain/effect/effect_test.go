package effect_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
)

func TestNewEffects_RejectsAnEffectWithoutAKind(t *testing.T) {
	_, err := effect.NewEffects([]effect.Effect{{}})

	require.ErrorIs(t, err, effect.ErrEffectEmpty)
}

func TestNewKind_AcceptsTheKindsOfTheEffects(t *testing.T) {
	for _, value := range []effect.Effect{
		effecttest.AttackModifier(1), effecttest.HitPointsModifier(1), effecttest.AttackOverride(t, 30), effecttest.HitPointsOverrideRange(t, 10, 70),
		effecttest.AttackMultiplier(t, 150), effect.NewNullifyOpponentTerrainEffect(), effect.NewStrikeFirstEffect(), effect.NewStrikeLastEffect(),
		effecttest.NullifyReceivedDamage(t, "fire"), effecttest.TollMultiplier(t, 150), effect.NewForbidInvasionEffect(), effect.NewForbidMovementEffect(),
	} {
		kind, err := effect.NewKind(value.Kind().String())

		require.NoError(t, err)
		require.Equal(t, value.Kind(), kind)
	}
	_, err := effect.NewKind("defensive")
	require.ErrorIs(t, err, effect.ErrKindUnknown)
}

func TestNewAttackOverride_RejectsNegative(t *testing.T) {
	_, err := effect.NewAttackOverride(-1)

	require.ErrorIs(t, err, effect.ErrAttackOverrideNegative)
}

// HP 0 は戦闘の始めに倒れるため 1 以上（core#178）
func TestNewHitPointsOverride_RejectsBelowOne(t *testing.T) {
	_, err := effect.NewHitPointsOverride(0)

	require.ErrorIs(t, err, effect.ErrHitPointsOverrideTooSmall)
}

// 固定の上書きは最小と最大が同じ範囲
func TestNewOverrideEffects_AcceptEqualBoundsAndRejectMaximumBelowMinimum(t *testing.T) {
	low, err := effect.NewAttackOverride(30)
	require.NoError(t, err)
	high, err := effect.NewAttackOverride(29)
	require.NoError(t, err)
	_, equalErr := effect.NewAttackOverrideEffect(low, low)
	_, attackErr := effect.NewAttackOverrideEffect(low, high)
	lowHitPoints, err := effect.NewHitPointsOverride(30)
	require.NoError(t, err)
	highHitPoints, err := effect.NewHitPointsOverride(29)
	require.NoError(t, err)
	_, hitPointsErr := effect.NewHitPointsOverrideEffect(lowHitPoints, highHitPoints)

	require.NoError(t, equalErr)
	require.ErrorIs(t, attackErr, effect.ErrOverrideMaximumLessThanMinimum)
	require.ErrorIs(t, hitPointsErr, effect.ErrOverrideMaximumLessThanMinimum)
}

func TestNewPercents_RejectBelowOne(t *testing.T) {
	_, attackErr := effect.NewAttackMultiplierPercent(0)
	_, tollErr := effect.NewTollMultiplierPercent(0)

	require.ErrorIs(t, attackErr, effect.ErrAttackMultiplierPercentTooSmall)
	require.ErrorIs(t, tollErr, effect.ErrTollMultiplierPercentTooSmall)
}

// 制約の属性は無とほかを一緒に選べる（クリーチャー自身の属性の「無は無だけ」は当てない。core#178）
func TestNewTargetCreatureElements_SortsAcceptsNeutralWithOthersAndRejectsInvalidValues(t *testing.T) {
	elements, err := effect.NewTargetCreatureElements([]string{"neutral", "water", "fire"})
	require.NoError(t, err)
	require.Equal(t, effect.TargetCreatureElements{effect.CreatureElementFire, effect.CreatureElementWater, effect.CreatureElementNeutral}, elements)

	_, emptyErr := effect.NewTargetCreatureElements(nil)
	_, unknownErr := effect.NewTargetCreatureElements([]string{"multi"})
	_, duplicatedErr := effect.NewTargetCreatureElements([]string{"fire", "fire"})
	require.ErrorIs(t, emptyErr, effect.ErrTargetCreatureElementsEmpty)
	require.ErrorIs(t, unknownErr, effect.ErrCreatureElementUnknown)
	require.ErrorIs(t, duplicatedErr, effect.ErrTargetCreatureElementsDuplicated)
}

func TestConstraints_AreSatisfiedWhenAnyOpponentCreatureElementMatchesEveryConstraint(t *testing.T) {
	strike := effecttest.AttackMultiplier(t, 150, "water", "wind").AttackMultiplier.Constraints

	require.True(t, strike.SatisfiedByOpponentCreatureElements([]effect.CreatureElement{effect.CreatureElementFire, effect.CreatureElementWind}))
	require.False(t, strike.SatisfiedByOpponentCreatureElements([]effect.CreatureElement{effect.CreatureElementFire, effect.CreatureElementEarth}))
	require.True(t, effect.Constraints{}.SatisfiedByOpponentCreatureElements([]effect.CreatureElement{effect.CreatureElementFire}))
}

func TestEffects_AreComparedByValueAndFoundByKind(t *testing.T) {
	spectre := effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 70), effecttest.HitPointsOverrideRange(t, 10, 70))

	require.True(t, spectre.Equal(effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 70), effecttest.HitPointsOverrideRange(t, 10, 70))))
	require.False(t, spectre.Equal(effecttest.Effects(t, effecttest.AttackOverrideRange(t, 10, 60), effecttest.HitPointsOverrideRange(t, 10, 70))))
	require.False(t, effecttest.Effects(t, effecttest.NullifyReceivedDamage(t, "fire")).Equal(effecttest.Effects(t, effecttest.NullifyReceivedDamage(t, "water"))))
	require.True(t, spectre.Has(effect.KindHitPointsOverride))
	require.False(t, spectre.Has(effect.KindStrikeFirst))
}

func TestNewDestructions_SortsAndRejectsEmptyUnknownAndDuplicated(t *testing.T) {
	destructions, err := effect.NewDestructions([]string{"board", "invading"})
	require.NoError(t, err)
	require.Equal(t, effect.Destructions{effect.DestructionInvading, effect.DestructionBoard}, destructions)

	_, emptyErr := effect.NewDestructions(nil)
	_, unknownErr := effect.NewDestructions([]string{"spell"})
	_, duplicatedErr := effect.NewDestructions([]string{"board", "board"})
	require.ErrorIs(t, emptyErr, effect.ErrDestructionsEmpty)
	require.ErrorIs(t, unknownErr, effect.ErrDestructionUnknown)
	require.ErrorIs(t, duplicatedErr, effect.ErrDestructionsDuplicated)
	_, amountErr := effect.NewDestructionMagicAmount(0)
	require.ErrorIs(t, amountErr, effect.ErrDestructionMagicAmountTooSmall)
}

func TestEffect_ActivatesOnlyOnTheChosenDestructions(t *testing.T) {
	phoenix := effecttest.ReturnToHandOnDestruction(t, effect.DestructionInvading, effect.DestructionDefending)
	cornfolk := effecttest.GainMagicOnDestruction(t, 200, effect.DestructionInvading, effect.DestructionDefending, effect.DestructionBoard)

	require.True(t, phoenix.ActivatesOn(effect.DestructionDefending))
	require.False(t, phoenix.ActivatesOn(effect.DestructionBoard))
	require.True(t, cornfolk.ActivatesOn(effect.DestructionBoard))
	require.False(t, effecttest.AttackModifier(10).ActivatesOn(effect.DestructionBoard))
	require.False(t, effecttest.Effects(t, cornfolk).Equal(effecttest.Effects(t, effecttest.GainMagicOnDestruction(t, 100, effect.DestructionInvading, effect.DestructionDefending, effect.DestructionBoard))))
}

func TestEffect_AcceptsCreaturesAsItemsOnlyOfTheElements(t *testing.T) {
	dryad := effecttest.UseCreatureAsItem(t, "earth", "neutral")

	require.True(t, dryad.AcceptsCreatureAsItem([]effect.CreatureElement{effect.CreatureElementEarth}))
	require.True(t, dryad.AcceptsCreatureAsItem([]effect.CreatureElement{effect.CreatureElementFire, effect.CreatureElementNeutral}))
	require.False(t, dryad.AcceptsCreatureAsItem([]effect.CreatureElement{effect.CreatureElementFire}))
	require.True(t, effecttest.UseCreatureAsItem(t).AcceptsCreatureAsItem([]effect.CreatureElement{effect.CreatureElementWind}))
	require.False(t, effecttest.AttackModifier(10).AcceptsCreatureAsItem([]effect.CreatureElement{effect.CreatureElementEarth}))
	require.Equal(t, effect.KindUseCreatureAsItem, dryad.Kind())
	require.False(t, effecttest.Effects(t, dryad).Equal(effecttest.Effects(t, effecttest.UseCreatureAsItem(t, "earth"))))
}

func TestNewCreatureElement_AcceptsTheFiveElements(t *testing.T) {
	for _, value := range []string{"fire", "earth", "water", "wind", "neutral"} {
		creatureElement, err := effect.NewCreatureElement(value)

		require.NoError(t, err)
		require.Equal(t, value, creatureElement.String())
	}
}

func TestNewCreatureElement_RejectsMulti(t *testing.T) {
	_, err := effect.NewCreatureElement("multi")

	require.ErrorIs(t, err, effect.ErrCreatureElementUnknown)
}
