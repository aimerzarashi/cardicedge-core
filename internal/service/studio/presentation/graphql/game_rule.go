package graphql

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

func toGameRuleMatchSpecInput(input model.ChangeGameRuleMatchSpecInput) command.GameRuleMatchSpecInput {
	return command.GameRuleMatchSpecInput{
		TotalCardCount:                   input.TotalCardCount,
		MaxCardDuplicates:                input.MaxCardDuplicates,
		MinPlayers:                       input.MinPlayers,
		MaxPlayers:                       input.MaxPlayers,
		MaxHandCards:                     input.MaxHandCards,
		StartingHandCards:                input.StartingHandCards,
		RewardCardsByRank:                input.RewardCardsByRank,
		LandLevelMultipliers:             input.LandLevelMultipliers,
		ChainMultipliers:                 input.ChainMultipliers,
		TollPercentage:                   input.TollPercentage,
		RelinquishPercentage:             input.RelinquishPercentage,
		TerrainBonusPerLevel:             input.TerrainBonusPerLevel,
		AdjacentTerritoryBonus:           input.AdjacentTerritoryBonus,
		LapHitPointsRecovery:             input.LapHitPointsRecovery,
		LandElementChangeMultiplier:      input.LandElementChangeMultiplier,
		MultiLandElementChangeMultiplier: input.MultiLandElementChangeMultiplier,
	}
}

func fromQueryGameRule(gameRule query.GameRule) *model.GameRule {
	match := gameRule.MatchSpec
	return &model.GameRule{
		ID:         gameRule.ID,
		Name:       gameRule.Name,
		Revision:   gameRule.Revision,
		PlayerSpec: &model.GameRulePlayerSpec{MaxDecks: gameRule.PlayerSpec.MaxDecks, MaxAvatars: gameRule.PlayerSpec.MaxAvatars},
		MatchSpec: &model.GameRuleMatchSpec{
			TotalCardCount:                   match.TotalCardCount,
			MaxCardDuplicates:                match.MaxCardDuplicates,
			MinPlayers:                       match.MinPlayers,
			MaxPlayers:                       match.MaxPlayers,
			MaxHandCards:                     match.MaxHandCards,
			StartingHandCards:                match.StartingHandCards,
			RewardCardsByRank:                match.RewardCardsByRank,
			LandLevelMultipliers:             match.LandLevelMultipliers,
			ChainMultipliers:                 match.ChainMultipliers,
			TollPercentage:                   match.TollPercentage,
			RelinquishPercentage:             match.RelinquishPercentage,
			TerrainBonusPerLevel:             match.TerrainBonusPerLevel,
			AdjacentTerritoryBonus:           match.AdjacentTerritoryBonus,
			LapHitPointsRecovery:             match.LapHitPointsRecovery,
			LandElementChangeMultiplier:      match.LandElementChangeMultiplier,
			MultiLandElementChangeMultiplier: match.MultiLandElementChangeMultiplier,
		},
	}
}

func toGameRuleConnection(connection pagination.Connection[query.GameRule]) *model.GameRuleConnection {
	edges := make([]*model.GameRuleEdge, 0, len(connection.Edges))
	for _, edge := range connection.Edges {
		edges = append(edges, &model.GameRuleEdge{Cursor: edge.Cursor, Node: fromQueryGameRule(edge.Node)})
	}
	return &model.GameRuleConnection{Edges: edges, PageInfo: toPageInfo(connection.PageInfo)}
}
