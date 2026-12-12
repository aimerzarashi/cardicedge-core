package readmodel

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

// game_rules の 1 行。NormalizedName は名前で引く・並べるための列、Metadata は表示用
type GameRule struct {
	GameRuleID     uuid.UUID
	NormalizedName string
	RegisteredAt   time.Time
	UpdatedAt      time.Time
	Metadata       GameRuleMetadata
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）。
// 起動時に登録するルールは人を持たないので、登録・更新した人は持たない（人が操作する分は、オペレーターの read model と何を見せるかを決めてから足す）
type GameRuleMetadata struct {
	RegisteredAt time.Time `json:"registered_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Name         string    `json:"name"`
	// 最後に当てたイベントの位置（domain_events.id）。画面が変える操作に渡す
	Revision   int64                      `json:"revision"`
	PlayerSpec GameRulePlayerSpecMetadata `json:"player_spec"`
	MatchSpec  GameRuleMatchSpecMetadata  `json:"match_spec"`
}

// ドメインの値の型にタグを付けない決まりのため、写した型を持つ
type GameRulePlayerSpecMetadata struct {
	MaxDecks   int `json:"max_decks"`
	MaxAvatars int `json:"max_avatars"`
}

type GameRuleMatchSpecMetadata struct {
	TotalCardCount                   int   `json:"total_card_count"`
	MaxCardDuplicates                int   `json:"max_card_duplicates"`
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

// ルールのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る。
// どのイベントも revision を進める（spec を変える操作は、名前の登録の後の位置を見て送ってくるため）
func (state GameRule) Evolve(position int64, event domain.Event) GameRule {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *gamerule.GameRuleRegisteredEvent:
		state.GameRuleID = e.PublicID
		state.RegisteredAt = occurredAt
		state.Metadata = GameRuleMetadata{
			RegisteredAt: occurredAt,
			PlayerSpec:   gameRulePlayerSpecMetadata(e.PlayerSpec),
			MatchSpec:    gameRuleMatchSpecMetadata(e.MatchSpec),
		}
	case *gamerule.GameRuleNameRegisteredEvent:
		state.NormalizedName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
	case *gamerule.GameRulePlayerSpecChangedEvent:
		state.Metadata.PlayerSpec = gameRulePlayerSpecMetadata(e.PlayerSpec)
	case *gamerule.GameRuleMatchSpecChangedEvent:
		state.Metadata.MatchSpec = gameRuleMatchSpecMetadata(e.MatchSpec)
	default:
		return state
	}
	state.UpdatedAt = occurredAt
	state.Metadata.UpdatedAt = occurredAt
	state.Metadata.Revision = position
	return state
}

func gameRulePlayerSpecMetadata(spec gamerule.PlayerSpec) GameRulePlayerSpecMetadata {
	return GameRulePlayerSpecMetadata{MaxDecks: spec.MaxDecks.Int(), MaxAvatars: spec.MaxAvatars.Int()}
}

func gameRuleMatchSpecMetadata(spec gamerule.MatchSpec) GameRuleMatchSpecMetadata {
	rewardCardsByRank := make([]int, len(spec.RewardCardsByRank))
	for i, count := range spec.RewardCardsByRank {
		rewardCardsByRank[i] = count.Int()
	}
	return GameRuleMatchSpecMetadata{
		TotalCardCount:                   spec.TotalCardCount.Int(),
		MaxCardDuplicates:                spec.MaxCardDuplicates.Int(),
		MinPlayers:                       spec.MinPlayers.Int(),
		MaxPlayers:                       spec.MaxPlayers.Int(),
		MaxHandCards:                     spec.MaxHandCards.Int(),
		StartingHandCards:                spec.StartingHandCards.Int(),
		RewardCardsByRank:                rewardCardsByRank,
		LandLevelMultipliers:             append([]int{}, spec.LandLevelMultipliers...),
		ChainMultipliers:                 append([]int{}, spec.ChainMultipliers...),
		TollPercentage:                   spec.TollPercentage.Int(),
		RelinquishPercentage:             spec.RelinquishPercentage.Int(),
		TerrainBonusPerLevel:             spec.TerrainBonusPerLevel.Int(),
		AdjacentTerritoryBonus:           spec.AdjacentTerritoryBonus.Int(),
		LapHitPointsRecovery:             spec.LapHitPointsRecovery.Int(),
		LandElementChangeMultiplier:      spec.LandElementChangeMultiplier.Int(),
		MultiLandElementChangeMultiplier: spec.MultiLandElementChangeMultiplier.Int(),
	}
}
