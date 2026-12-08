package readmodel

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
)

// game_rules の 1 行。NormalizedName は名前で引くための列、Metadata は表示用
type GameRules struct {
	GameRulesID    uuid.UUID
	NormalizedName string
	RegisteredAt   time.Time
	UpdatedAt      time.Time
	Metadata       GameRulesMetadata
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）。
// 起動時に登録するルールは人を持たないので、登録・更新した人は持たない（人が登録する操作の分は、オペレーターの read model と何を見せるかを決めてから足す）
type GameRulesMetadata struct {
	RegisteredAt time.Time               `json:"registered_at"`
	UpdatedAt    time.Time               `json:"updated_at"`
	Name         string                  `json:"name"`
	Rules        GameRulesValuesMetadata `json:"rules"`
}

// ドメインの値の型にタグを付けない決まりのため、写した型を持つ。game に写すときの約束になる
type GameRulesValuesMetadata struct {
	Player GameRulesPlayerMetadata `json:"player"`
	Deck   GameRulesDeckMetadata   `json:"deck"`
	Match  GameRulesMatchMetadata  `json:"match"`
}

type GameRulesPlayerMetadata struct {
	MaxDecks   int `json:"max_decks"`
	MaxAvatars int `json:"max_avatars"`
}

type GameRulesDeckMetadata struct {
	TotalCardCount    int `json:"total_card_count"`
	MaxCardDuplicates int `json:"max_card_duplicates"`
}

type GameRulesMatchMetadata struct {
	MinPlayers                       int   `json:"min_players"`
	MaxPlayers                       int   `json:"max_players"`
	MaxHandCards                     int   `json:"max_hand_cards"`
	StartingHandCards                int   `json:"starting_hand_cards"`
	RewardCardsByRank                []int `json:"reward_cards_by_rank"`
	LandLevelMultipliers             []int `json:"land_level_multipliers"`
	ChainMultipliers                 []int `json:"chain_multipliers"`
	TollPercentage                   int   `json:"toll_percentage"`
	RelinquishPercentage             int   `json:"relinquish_percentage"`
	TerrainBonusPerLevel             int   `json:"terrain_bonus_per_level"`
	AdjacentTerritoryBonus           int   `json:"adjacent_territory_bonus"`
	LapHitPointsRecovery             int   `json:"lap_hit_points_recovery"`
	LandElementChangeMultiplier      int   `json:"land_element_change_multiplier"`
	MultiLandElementChangeMultiplier int   `json:"multi_land_element_change_multiplier"`
}

// ルールのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る
func (state GameRules) Evolve(event domain.Event) GameRules {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *gamerules.GameRulesRegisteredEvent:
		state.GameRulesID = e.PublicID
		state.RegisteredAt = occurredAt
		state.UpdatedAt = occurredAt
		state.Metadata = GameRulesMetadata{
			RegisteredAt: occurredAt,
			UpdatedAt:    occurredAt,
			Rules:        gameRulesValuesMetadata(e.Rules),
		}
	case *gamerules.GameRulesNameRegisteredEvent:
		state.NormalizedName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state.UpdatedAt = occurredAt
		state.Metadata.UpdatedAt = occurredAt
	}
	return state
}

func gameRulesValuesMetadata(rules gamerules.Rules) GameRulesValuesMetadata {
	match := rules.Match
	rewardCardsByRank := make([]int, len(match.RewardCardsByRank))
	for i, count := range match.RewardCardsByRank {
		rewardCardsByRank[i] = count.Int()
	}
	return GameRulesValuesMetadata{
		Player: GameRulesPlayerMetadata{MaxDecks: rules.Player.MaxDecks.Int(), MaxAvatars: rules.Player.MaxAvatars.Int()},
		Deck:   GameRulesDeckMetadata{TotalCardCount: rules.Deck.TotalCardCount.Int(), MaxCardDuplicates: rules.Deck.MaxCardDuplicates.Int()},
		Match: GameRulesMatchMetadata{
			MinPlayers:                       match.MinPlayers.Int(),
			MaxPlayers:                       match.MaxPlayers.Int(),
			MaxHandCards:                     match.MaxHandCards.Int(),
			StartingHandCards:                match.StartingHandCards.Int(),
			RewardCardsByRank:                rewardCardsByRank,
			LandLevelMultipliers:             append([]int{}, match.LandLevelMultipliers...),
			ChainMultipliers:                 append([]int{}, match.ChainMultipliers...),
			TollPercentage:                   match.TollPercentage.Int(),
			RelinquishPercentage:             match.RelinquishPercentage.Int(),
			TerrainBonusPerLevel:             match.TerrainBonusPerLevel.Int(),
			AdjacentTerritoryBonus:           match.AdjacentTerritoryBonus.Int(),
			LapHitPointsRecovery:             match.LapHitPointsRecovery.Int(),
			LandElementChangeMultiplier:      match.LandElementChangeMultiplier.Int(),
			MultiLandElementChangeMultiplier: match.MultiLandElementChangeMultiplier.Int(),
		},
	}
}
