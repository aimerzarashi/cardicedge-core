package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 名前は書いたまま表示用に持ち、引くための列には比べ方をそろえた名前を持つ
func TestGameRules_EvolveKeepsRulesAndName(t *testing.T) {
	gameRulesID, err := gamerules.NewID(1)
	require.NoError(t, err)
	name, err := gamerules.NewName("Ｓｔａｎｄａｒｄ")
	require.NoError(t, err)
	publicID := uuid.New()
	registeredAt := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	namedAt := registeredAt.Add(time.Millisecond)
	events := []domain.Event{
		&gamerules.GameRulesRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), GameRulesID: gameRulesID, PublicID: publicID, Rules: gamerules.Defaults()},
		&gamerules.GameRulesNameRegisteredEvent{EventMeta: domain.NewEventMeta(namedAt), Name: name, GameRulesID: gameRulesID},
	}

	var state readmodel.GameRules
	for _, event := range events {
		state = state.Evolve(event)
	}

	player := readmodel.GameRulesPlayerMetadata{MaxDecks: 10, MaxAvatars: 5}
	deck := readmodel.GameRulesDeckMetadata{TotalCardCount: 40, MaxCardDuplicates: 4}
	match := readmodel.GameRulesMatchMetadata{
		MinPlayers:                       2,
		MaxPlayers:                       4,
		MaxHandCards:                     6,
		StartingHandCards:                5,
		RewardCardsByRank:                []int{3, 2, 1, 1},
		LandLevelMultipliers:             []int{1, 2, 4, 8, 16},
		ChainMultipliers:                 []int{100, 150, 200, 250, 300},
		TollPercentage:                   60,
		RelinquishPercentage:             80,
		TerrainBonusPerLevel:             10,
		AdjacentTerritoryBonus:           10,
		LapHitPointsRecovery:             10,
		LandElementChangeMultiplier:      2,
		MultiLandElementChangeMultiplier: 1,
	}
	rules := readmodel.GameRulesValuesMetadata{Player: player, Deck: deck, Match: match}
	metadata := readmodel.GameRulesMetadata{RegisteredAt: registeredAt, UpdatedAt: namedAt, Name: "Ｓｔａｎｄａｒｄ", Rules: rules}
	require.Equal(t, readmodel.GameRules{
		GameRulesID:    publicID,
		NormalizedName: "standard",
		RegisteredAt:   registeredAt,
		UpdatedAt:      namedAt,
		Metadata:       metadata,
	}, state)
}
