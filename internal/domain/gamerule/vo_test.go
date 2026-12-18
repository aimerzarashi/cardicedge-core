package gamerule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

func TestNewMatchSpec_RejectsCrossFieldViolations(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, spec *gamerule.MatchSpec)
		want   error
	}{
		{
			name: "max_players_below_min_players",
			change: func(t *testing.T, spec *gamerule.MatchSpec) {
				minPlayers, err := gamerule.NewMinPlayers(5)
				require.NoError(t, err)
				spec.MinPlayers = minPlayers
			},
			want: gamerule.ErrMaxPlayersBelowMinPlayers,
		},
		{
			name: "starting_hand_cards_above_max_hand_cards",
			change: func(t *testing.T, spec *gamerule.MatchSpec) {
				maxHandCards, err := gamerule.NewMaxHandCards(4)
				require.NoError(t, err)
				spec.MaxHandCards = maxHandCards
			},
			want: gamerule.ErrStartingHandCardsAboveMaxHandCards,
		},
		{
			name: "starting_hand_cards_above_deck_total_count",
			change: func(t *testing.T, spec *gamerule.MatchSpec) {
				startingHandCards, startingErr := gamerule.NewStartingHandCards(41)
				require.NoError(t, startingErr)
				spec.StartingHandCards = startingHandCards
				maxHandCards, maxErr := gamerule.NewMaxHandCards(50)
				require.NoError(t, maxErr)
				spec.MaxHandCards = maxHandCards
			},
			want: gamerule.ErrStartingHandCardsAboveDeckTotalCount,
		},
		{
			name: "empty_chain_multipliers",
			change: func(_ *testing.T, spec *gamerule.MatchSpec) {
				spec.ChainMultipliers = nil
			},
			want: gamerule.ErrChainMultipliersEmpty,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := gamerule.DefaultMatchSpec()
			tt.change(t, &spec)

			_, err := gamerule.NewMatchSpec(spec)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestNewMatchSpec_AcceptsEqualBounds(t *testing.T) {
	spec := gamerule.DefaultMatchSpec()
	maxPlayers, playersErr := gamerule.NewMaxPlayers(spec.MinPlayers.Int())
	require.NoError(t, playersErr)
	spec.MaxPlayers = maxPlayers
	maxHandCards, handCardsErr := gamerule.NewMaxHandCards(spec.StartingHandCards.Int())
	require.NoError(t, handCardsErr)
	spec.MaxHandCards = maxHandCards

	_, specErr := gamerule.NewMatchSpec(spec)

	require.NoError(t, specErr)
}
