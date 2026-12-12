package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

func TestStudioRuleWriter_GetReturnsUpsertedRulesByInternalID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newStudioRuleIdentifier(t, ctx)
	writer := repository.NewStudioRuleWriter(ids)
	studioRuleID, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := studioRuleRow(publicID, uuid.NewString()[:8])
	require.NoError(t, writer.Upsert(ctx, state))

	got, err := writer.Get(ctx, studioRuleID)

	require.NoError(t, err)
	require.True(t, got.RegisteredAt.Equal(state.RegisteredAt))
	require.True(t, got.UpdatedAt.Equal(state.UpdatedAt))
	got.RegisteredAt, got.UpdatedAt = state.RegisteredAt, state.UpdatedAt
	require.Equal(t, state, got)
}

func TestStudioRuleWriter_GetRejectsRulesNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newStudioRuleIdentifier(t, ctx)
	writer := repository.NewStudioRuleWriter(ids)
	studioRuleID, _, err := ids.Issue(ctx)
	require.NoError(t, err)

	_, getErr := writer.Get(ctx, studioRuleID)

	require.ErrorIs(t, getErr, repository.ErrStudioRuleNotProjected)
}

func TestStudioRuleReader_GetReadsTheRuleByPublicID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newStudioRuleIdentifier(t, ctx)
	_, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := studioRuleRow(publicID, uuid.NewString()[:8])
	require.NoError(t, repository.NewStudioRuleWriter(ids).Upsert(ctx, state))

	got, err := repository.NewStudioRuleReader().Get(ctx, publicID)

	require.NoError(t, err)
	require.Equal(t, query.StudioRule{ID: publicID, Name: state.Metadata.Name, Revision: state.Metadata.Revision, BoardSpec: state.Metadata.BoardSpec}, got)
}

func TestStudioRuleReader_GetRejectsRuleNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)

	_, err := repository.NewStudioRuleReader().Get(ctx, uuid.New())

	require.ErrorIs(t, err, query.ErrStudioRuleNotFound)
}

// 並べ方は GameRuleReader.List と同じ
func TestStudioRuleReader_ListReadsInNameOrderAfterTheCursor(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	ids := newStudioRuleIdentifier(t, ctx)
	writer := repository.NewStudioRuleWriter(ids)
	for _, name := range []string{"b", "a"} {
		_, publicID, err := ids.Issue(ctx)
		require.NoError(t, err)
		require.NoError(t, writer.Upsert(ctx, studioRuleRow(publicID, name)))
	}
	reader := repository.NewStudioRuleReader()

	firstPage, err := reader.List(ctx, query.ListRulesCondition{Limit: 1})
	require.NoError(t, err)
	after := firstPage[0].Cursor
	secondPage, err := reader.List(ctx, query.ListRulesCondition{After: &after, Limit: 1})

	require.NoError(t, err)
	require.Equal(t, "a", firstPage[0].Cursor.SortName)
	require.Equal(t, "Rules a", firstPage[0].StudioRule.Name)
	require.Len(t, secondPage, 1)
	require.Equal(t, "b", secondPage[0].Cursor.SortName)
}

func newStudioRuleIdentifier(t *testing.T, ctx context.Context) domain.Identifier[studiorule.ID] {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	return identifier.New(registry, studiorule.NewID)
}

func studioRuleRow(publicID uuid.UUID, normalizedName string) readmodel.StudioRule {
	registeredAt := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := registeredAt.Add(time.Millisecond)
	board := readmodel.StudioRuleBoardSpecMetadata{MinSize: 1, MaxSize: 32}
	metadata := readmodel.StudioRuleMetadata{RegisteredAt: registeredAt, UpdatedAt: updatedAt, Name: "Rules " + normalizedName, Revision: 3, BoardSpec: board}
	return readmodel.StudioRule{
		StudioRuleID:   publicID,
		NormalizedName: normalizedName,
		RegisteredAt:   registeredAt,
		UpdatedAt:      updatedAt,
		Metadata:       metadata,
	}
}
