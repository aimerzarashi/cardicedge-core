package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 名前は書いたまま表示用に持ち、引くための列には比べ方をそろえた名前を持つ。どのイベントも revision と更新の日時を進める
func TestGameRule_EvolveKeepsSpecsNameAndRevision(t *testing.T) {
	gameRuleID, err := gamerule.NewID(1)
	require.NoError(t, err)
	operatorID, err := operator.NewID(2)
	require.NoError(t, err)
	name, err := gamerule.NewName("Ｓｔａｎｄａｒｄ")
	require.NoError(t, err)
	publicID := uuid.New()
	registeredAt := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	changedAt := registeredAt.Add(time.Minute)
	matchSpec := gamerule.DefaultMatchSpec()
	matchSpec.TollPercentage, err = gamerule.NewTollPercentage(50)
	require.NoError(t, err)
	events := []struct {
		position int64
		event    domain.Event
	}{
		{1, &gamerule.GameRuleRegisteredEvent{
			EventMeta: domain.NewEventMeta(registeredAt), GameRuleID: gameRuleID, PublicID: publicID,
			PlayerSpec: gamerule.DefaultPlayerSpec(), MatchSpec: gamerule.DefaultMatchSpec(),
		}},
		{2, &gamerule.GameRuleNameRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), Name: name, GameRuleID: gameRuleID}},
		{7, &gamerule.GameRuleMatchSpecChangedEvent{EventMeta: domain.NewEventMeta(changedAt), GameRuleID: gameRuleID, MatchSpec: matchSpec, ChangedByOperatorID: operatorID}},
	}

	var state readmodel.GameRule
	for _, e := range events {
		state = state.Evolve(e.position, e.event)
	}

	match := readmodel.GameRuleMatchSpecMetadata{
		TotalCardCount:                   40,
		MaxCardDuplicates:                4,
		MinPlayers:                       2,
		MaxPlayers:                       4,
		MaxHandCards:                     6,
		StartingHandCards:                5,
		RewardCardsByRank:                []int{3, 2, 1, 1},
		LandLevelMultipliers:             []int{1, 2, 4, 8, 16},
		ChainMultipliers:                 []int{100, 150, 200, 250, 300},
		TollPercentage:                   50,
		RelinquishPercentage:             80,
		TerrainBonusPerLevel:             10,
		AdjacentTerritoryBonus:           10,
		LapHitPointsRecovery:             10,
		LandElementChangeMultiplier:      2,
		MultiLandElementChangeMultiplier: 1,
	}
	player := readmodel.GameRulePlayerSpecMetadata{MaxDecks: 10, MaxAvatars: 5}
	metadata := readmodel.GameRuleMetadata{
		RegisteredAt: registeredAt, UpdatedAt: changedAt, Name: "Ｓｔａｎｄａｒｄ", Revision: 7, PlayerSpec: player, MatchSpec: match,
	}
	require.Equal(t, readmodel.GameRule{
		GameRuleID:     publicID,
		NormalizedName: "standard",
		RegisteredAt:   registeredAt,
		UpdatedAt:      changedAt,
		Metadata:       metadata,
	}, state)
}
