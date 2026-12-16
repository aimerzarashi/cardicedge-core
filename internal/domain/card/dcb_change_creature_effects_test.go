package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
)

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
