package identifier_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
)

func TestIdentifier_ResolvesIssuedIDsBothWays(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newOperatorIdentifier(t, ctx)
	operatorID, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)

	resolved, err := ids.Resolve(ctx, publicID)
	require.NoError(t, err)
	resolvedPublicID, err := ids.PublicID(ctx, operatorID)

	require.NoError(t, err)
	require.Equal(t, operatorID, resolved)
	require.Equal(t, publicID, resolvedPublicID)
}

func TestIdentifier_ReturnsEntityNotFoundForUnknownID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newOperatorIdentifier(t, ctx)
	operatorID, _, err := ids.Issue(ctx)
	require.NoError(t, err)
	unknownID, err := operator.NewID(operatorID.Int64() + 1_000_000_000)
	require.NoError(t, err)

	_, resolveErr := ids.Resolve(ctx, uuid.New())
	_, publicIDErr := ids.PublicID(ctx, unknownID)

	require.ErrorIs(t, resolveErr, domain.ErrEntityNotFound)
	require.ErrorIs(t, publicIDErr, domain.ErrEntityNotFound)
}

// 無い公開 ID は結果に入れず、エラーにしない
func TestIdentifier_ResolveAllSkipsUnknownIDs(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newOperatorIdentifier(t, ctx)
	firstID, firstPublicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	secondID, secondPublicID, err := ids.Issue(ctx)
	require.NoError(t, err)

	resolved, err := ids.ResolveAll(ctx, []uuid.UUID{firstPublicID, uuid.New(), secondPublicID})

	require.NoError(t, err)
	require.Equal(t, map[uuid.UUID]operator.ID{firstPublicID: firstID, secondPublicID: secondID}, resolved)
}

// 無い内部 ID は結果に入れず、エラーにしない
func TestIdentifier_PublicIDsSkipsUnknownIDs(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newOperatorIdentifier(t, ctx)
	firstID, firstPublicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	secondID, secondPublicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	unknownID, err := operator.NewID(secondID.Int64() + 1_000_000_000)
	require.NoError(t, err)

	publicIDs, err := ids.PublicIDs(ctx, []operator.ID{firstID, unknownID, secondID})

	require.NoError(t, err)
	require.Equal(t, map[operator.ID]uuid.UUID{firstID: firstPublicID, secondID: secondPublicID}, publicIDs)
}

func newOperatorIdentifier(t *testing.T, ctx context.Context) domain.Identifier[operator.ID] {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	return identifier.New(registry, operator.NewID)
}
