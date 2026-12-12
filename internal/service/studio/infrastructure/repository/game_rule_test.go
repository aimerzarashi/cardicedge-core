package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

func TestGameRuleWriter_GetReturnsUpsertedRulesByInternalID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newGameRuleIdentifier(t, ctx)
	writer := repository.NewGameRuleWriter(ids)
	gameRuleID, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := gameRuleRow(publicID, uuid.NewString()[:8])
	require.NoError(t, writer.Upsert(ctx, state))

	got, err := writer.Get(ctx, gameRuleID)

	require.NoError(t, err)
	require.True(t, got.RegisteredAt.Equal(state.RegisteredAt))
	require.True(t, got.UpdatedAt.Equal(state.UpdatedAt))
	// 列の時刻は DB の時間帯で読み戻るので、比べた後に metadata と同じ UTC にそろえて全体を比べる
	got.RegisteredAt, got.UpdatedAt = state.RegisteredAt, state.UpdatedAt
	require.Equal(t, state, got)
}

func TestGameRuleWriter_GetRejectsRulesNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newGameRuleIdentifier(t, ctx)
	writer := repository.NewGameRuleWriter(ids)
	gameRuleID, _, err := ids.Issue(ctx)
	require.NoError(t, err)

	_, getErr := writer.Get(ctx, gameRuleID)

	require.ErrorIs(t, getErr, repository.ErrGameRuleNotProjected)
}

func TestGameRuleReader_GetReadsTheRuleByPublicID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newGameRuleIdentifier(t, ctx)
	_, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := gameRuleRow(publicID, uuid.NewString()[:8])
	require.NoError(t, repository.NewGameRuleWriter(ids).Upsert(ctx, state))

	got, err := repository.NewGameRuleReader().Get(ctx, publicID)

	require.NoError(t, err)
	require.Equal(t, query.GameRule{
		ID: publicID, Name: state.Metadata.Name, Revision: state.Metadata.Revision, PlayerSpec: state.Metadata.PlayerSpec, MatchSpec: state.Metadata.MatchSpec,
	}, got)
}

func TestGameRuleReader_GetRejectsRuleNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)

	_, err := repository.NewGameRuleReader().Get(ctx, uuid.New())

	require.ErrorIs(t, err, query.ErrGameRuleNotFound)
}

// 正規化した名前の順に並べ、続きはカーソルより後から読む。ほかのテストの行が無い DB で確かめる
func TestGameRuleReader_ListReadsInNameOrderAfterTheCursor(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	ids := newGameRuleIdentifier(t, ctx)
	writer := repository.NewGameRuleWriter(ids)
	for _, name := range []string{"b", "c", "a"} {
		_, publicID, err := ids.Issue(ctx)
		require.NoError(t, err)
		require.NoError(t, writer.Upsert(ctx, gameRuleRow(publicID, name)))
	}
	reader := repository.NewGameRuleReader()

	firstPage, err := reader.List(ctx, query.ListRulesCondition{Limit: 2})
	require.NoError(t, err)
	after := firstPage[1].Cursor
	secondPage, err := reader.List(ctx, query.ListRulesCondition{After: &after, Limit: 2})

	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, gameRuleSortNames(firstPage))
	require.Equal(t, []string{"c"}, gameRuleSortNames(secondPage))
	require.Equal(t, "Rules a", firstPage[0].GameRule.Name)
}

func gameRuleSortNames(rows []query.GameRuleListRow) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.Cursor.SortName
	}
	return names
}

func newGameRuleIdentifier(t *testing.T, ctx context.Context) domain.Identifier[gamerule.ID] {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	return identifier.New(registry, gamerule.NewID)
}

// 名前は表示用（大文字）と引くための列（小文字）を分けて書く
func gameRuleRow(publicID uuid.UUID, normalizedName string) readmodel.GameRule {
	// DB の時刻はマイクロ秒までなので、読み戻した時刻と比べられるようにそろえる
	registeredAt := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := registeredAt.Add(time.Millisecond)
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
		TollPercentage:                   60,
		RelinquishPercentage:             80,
		TerrainBonusPerLevel:             10,
		AdjacentTerritoryBonus:           10,
		LapHitPointsRecovery:             10,
		LandElementChangeMultiplier:      2,
		MultiLandElementChangeMultiplier: 1,
	}
	player := readmodel.GameRulePlayerSpecMetadata{MaxDecks: 10, MaxAvatars: 5}
	metadata := readmodel.GameRuleMetadata{
		RegisteredAt: registeredAt, UpdatedAt: updatedAt, Name: "Rules " + normalizedName, Revision: 3, PlayerSpec: player, MatchSpec: match,
	}
	return readmodel.GameRule{
		GameRuleID:     publicID,
		NormalizedName: normalizedName,
		RegisteredAt:   registeredAt,
		UpdatedAt:      updatedAt,
		Metadata:       metadata,
	}
}
