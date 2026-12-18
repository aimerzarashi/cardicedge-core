package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
)

func TestDecideChangeCreatureEffects_RejectsEffectsNotAllowedForCreatures(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	for _, notAllowed := range []effect.Effect{effecttest.AttackMultiplier(t, 150), effect.NewNullifyOpponentTerrainEffect()} {
		command := card.ChangeCreatureEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, notAllowed)}

		_, err := command.Decide(evolve(t, command, history...), changedAt)

		require.ErrorIs(t, err, card.ErrCreatureEffectNotAllowed)
	}
}

// 先に攻撃すると後に攻撃するは一緒に持てない（2026-11-11 オーナー。core#158）。ほかの種類は重ねて持てる（アイテムと同じ）
func TestDecideChangeCreatureEffects_RejectsStrikeFirstWithStrikeLastButAllowsTheSameKindTwice(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	conflicted := card.ChangeCreatureEffectsCommand{CardID: f.id, Effects: effecttest.Effects(t, effect.NewStrikeFirstEffect(), effect.NewStrikeLastEffect())}

	_, err := conflicted.Decide(evolve(t, conflicted, history...), changedAt)
	require.ErrorIs(t, err, card.ErrCreatureEffectsConflicted)

	twice := effecttest.Effects(t, effecttest.NullifyReceivedDamage(t, "fire"), effecttest.NullifyReceivedDamage(t, "water"))
	events := decide(t, card.ChangeCreatureEffectsCommand{CardID: f.id, Effects: twice}, history...)
	require.Len(t, events, 1)
}
