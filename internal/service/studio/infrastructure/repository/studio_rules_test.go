package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

func TestStudioRulesWriter_GetReturnsUpsertedRulesByInternalID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newStudioRulesIdentifier(t, ctx)
	writer := repository.NewStudioRulesWriter(ids)
	studioRulesID, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := studioRulesRow(publicID, uuid.NewString()[:8])
	require.NoError(t, writer.Upsert(ctx, state))

	got, err := writer.Get(ctx, studioRulesID)

	require.NoError(t, err)
	require.True(t, got.RegisteredAt.Equal(state.RegisteredAt))
	require.True(t, got.UpdatedAt.Equal(state.UpdatedAt))
	got.RegisteredAt, got.UpdatedAt = state.RegisteredAt, state.UpdatedAt
	require.Equal(t, state, got)
}

func TestStudioRulesWriter_GetRejectsRulesNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newStudioRulesIdentifier(t, ctx)
	writer := repository.NewStudioRulesWriter(ids)
	studioRulesID, _, err := ids.Issue(ctx)
	require.NoError(t, err)

	_, getErr := writer.Get(ctx, studioRulesID)

	require.ErrorIs(t, getErr, repository.ErrStudioRulesNotProjected)
}

func TestStudioRulesReader_GetByNameReadsRulesWithTheNormalizedName(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newStudioRulesIdentifier(t, ctx)
	_, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	state := studioRulesRow(publicID, uuid.NewString()[:8])
	require.NoError(t, repository.NewStudioRulesWriter(ids).Upsert(ctx, state))

	got, err := repository.NewStudioRulesReader().GetByName(ctx, state.NormalizedName)

	require.NoError(t, err)
	require.Equal(t, query.StudioRules{ID: publicID, Name: state.Metadata.Name, Rules: state.Metadata.Rules}, got)
}

func TestStudioRulesReader_GetByNameRejectsRulesNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)

	_, err := repository.NewStudioRulesReader().GetByName(ctx, uuid.NewString())

	require.ErrorIs(t, err, query.ErrStudioRulesNotProjected)
}

func newStudioRulesIdentifier(t *testing.T, ctx context.Context) domain.Identifier[studiorules.ID] {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	return identifier.New(registry, studiorules.NewID)
}

func studioRulesRow(publicID uuid.UUID, normalizedName string) readmodel.StudioRules {
	registeredAt := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := registeredAt.Add(time.Millisecond)
	board := readmodel.StudioRulesBoardMetadata{MinSize: 1, MaxSize: 32}
	rules := readmodel.StudioRulesValuesMetadata{Board: board}
	metadata := readmodel.StudioRulesMetadata{RegisteredAt: registeredAt, UpdatedAt: updatedAt, Name: "Rules " + normalizedName, Rules: rules}
	return readmodel.StudioRules{
		StudioRulesID:  publicID,
		NormalizedName: normalizedName,
		RegisteredAt:   registeredAt,
		UpdatedAt:      updatedAt,
		Metadata:       metadata,
	}
}
