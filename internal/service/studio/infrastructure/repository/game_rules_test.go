package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

func TestGameRulesWriter_GetReturnsUpsertedRulesByInternalID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newGameRulesIdentifier(t, ctx)
	writer := repository.NewGameRulesWriter(ids)
	gameRulesID, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := gameRulesRow(publicID, uuid.NewString()[:8])
	require.NoError(t, writer.Upsert(ctx, state))

	got, err := writer.Get(ctx, gameRulesID)

	require.NoError(t, err)
	require.True(t, got.RegisteredAt.Equal(state.RegisteredAt))
	require.True(t, got.UpdatedAt.Equal(state.UpdatedAt))
	// 列の時刻は DB の時間帯で読み戻るので、比べた後に metadata と同じ UTC にそろえて全体を比べる
	got.RegisteredAt, got.UpdatedAt = state.RegisteredAt, state.UpdatedAt
	require.Equal(t, state, got)
}

func TestGameRulesWriter_GetRejectsRulesNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newGameRulesIdentifier(t, ctx)
	writer := repository.NewGameRulesWriter(ids)
	gameRulesID, _, err := ids.Issue(ctx)
	require.NoError(t, err)

	_, getErr := writer.Get(ctx, gameRulesID)

	require.ErrorIs(t, getErr, repository.ErrGameRulesNotProjected)
}

func TestGameRulesReader_GetByNameReadsRulesWithTheNormalizedName(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newGameRulesIdentifier(t, ctx)
	_, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := gameRulesRow(publicID, uuid.NewString()[:8])
	require.NoError(t, repository.NewGameRulesWriter(ids).Upsert(ctx, state))

	got, err := repository.NewGameRulesReader().GetByName(ctx, state.NormalizedName)

	require.NoError(t, err)
	require.Equal(t, query.GameRules{ID: publicID, Name: state.Metadata.Name, Rules: state.Metadata.Rules}, got)
}

func TestGameRulesReader_GetByNameRejectsRulesNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)

	_, err := repository.NewGameRulesReader().GetByName(ctx, uuid.NewString())

	require.ErrorIs(t, err, query.ErrGameRulesNotProjected)
}

func newGameRulesIdentifier(t *testing.T, ctx context.Context) domain.Identifier[gamerules.ID] {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	return identifier.New(registry, gamerules.NewID)
}

// 名前は表示用（大文字）と引くための列（小文字）を分けて書く
func gameRulesRow(publicID uuid.UUID, normalizedName string) readmodel.GameRules {
	// DB の時刻はマイクロ秒までなので、読み戻した時刻と比べられるようにそろえる
	registeredAt := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := registeredAt.Add(time.Millisecond)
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
	metadata := readmodel.GameRulesMetadata{RegisteredAt: registeredAt, UpdatedAt: updatedAt, Name: "Rules " + normalizedName, Rules: rules}
	return readmodel.GameRules{
		GameRulesID:    publicID,
		NormalizedName: normalizedName,
		RegisteredAt:   registeredAt,
		UpdatedAt:      updatedAt,
		Metadata:       metadata,
	}
}
