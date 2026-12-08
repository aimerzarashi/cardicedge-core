package graphql

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

func toGameRulesValuesInput(input model.RegisterGameRulesInput) command.GameRulesValuesInput {
	match := input.Match
	return command.GameRulesValuesInput{
		MaxDecks:                         input.Player.MaxDecks,
		MaxAvatars:                       input.Player.MaxAvatars,
		TotalCardCount:                   input.Deck.TotalCardCount,
		MaxCardDuplicates:                input.Deck.MaxCardDuplicates,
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
	}
}

func fromQueryGameRules(gameRules query.GameRules) *model.GameRules {
	match := gameRules.Rules.Match
	return &model.GameRules{Match: &model.MatchRules{
		MinPlayers:        match.MinPlayers,
		MaxPlayers:        match.MaxPlayers,
		MaxHandCards:      match.MaxHandCards,
		StartingHandCards: match.StartingHandCards,
	}}
}
