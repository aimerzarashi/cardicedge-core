package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

func TestOperatorReader_ListReadsNewestFirstUntilAsOf(t *testing.T) {
	ctx := rdbtest.Tx(t)
	writer := repository.NewOperatorWriter(newOperatorIdentifier(t, ctx))
	reader := repository.NewOperatorReader()
	base := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	// 同じ日時の 2 人は公開 ID の大きい方が先
	tiedSmall, tiedLarge := orderedIDs()
	upsertOperator(t, ctx, writer, tiedSmall, base)
	upsertOperator(t, ctx, writer, tiedLarge, base)
	newer := upsertOperator(t, ctx, writer, uuid.New(), base.Add(time.Minute))
	upsertOperator(t, ctx, writer, uuid.New(), base.Add(3*time.Minute))
	asOf := base.Add(2 * time.Minute)

	firstPage, err := reader.List(ctx, query.ListOperatorsCondition{AsOf: asOf, Limit: 2})
	require.NoError(t, err)
	after := query.OperatorListCursor{AsOf: asOf, UpdatedAt: firstPage[1].UpdatedAt, OperatorID: firstPage[1].ID}
	nextPage, err := reader.List(ctx, query.ListOperatorsCondition{AsOf: asOf, After: &after, Limit: 2})
	require.NoError(t, err)

	require.Equal(t, []uuid.UUID{newer, tiedLarge}, operatorIDs(firstPage))
	require.Equal(t, []uuid.UUID{tiedSmall}, operatorIDs(nextPage))
}

func TestOperatorReader_GetReturnsOperatorByPublicID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	writer := repository.NewOperatorWriter(newOperatorIdentifier(t, ctx))
	reader := repository.NewOperatorReader()
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	publicID := upsertOperator(t, ctx, writer, uuid.New(), at)

	got, err := reader.Get(ctx, publicID)

	require.NoError(t, err)
	require.Equal(t, publicID, got.ID)
	require.True(t, got.UpdatedAt.Equal(at))
	require.Equal(t, []readmodel.OperatorEmail{{Email: "a@example.com", RegisteredAt: at}}, got.Emails)
	require.Equal(t, []readmodel.OperatorSubject{}, got.Subjects)
}

func TestOperatorReader_GetRejectsOperatorNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)
	reader := repository.NewOperatorReader()

	_, err := reader.Get(ctx, uuid.New())

	require.ErrorIs(t, err, query.ErrOperatorNotProjected)
}

func upsertOperator(t *testing.T, ctx context.Context, writer *repository.OperatorWriter, publicID uuid.UUID, at time.Time) uuid.UUID {
	t.Helper()
	metadata := readmodel.OperatorMetadata{
		RegisteredAt: at,
		UpdatedAt:    at,
		Emails:       []readmodel.OperatorEmail{{Email: "a@example.com", RegisteredAt: at}},
		Subjects:     []readmodel.OperatorSubject{},
	}
	state := readmodel.Operator{OperatorID: publicID, RegisteredAt: at, UpdatedAt: at, Metadata: metadata}
	require.NoError(t, writer.Upsert(ctx, state))
	return publicID
}

// DB の uuid の比べ方（バイトの順）は、文字列の比べ方と同じ
func orderedIDs() (uuid.UUID, uuid.UUID) {
	a, b := uuid.New(), uuid.New()
	if a.String() > b.String() {
		return b, a
	}
	return a, b
}

func operatorIDs(operators []query.Operator) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(operators))
	for _, operator := range operators {
		ids = append(ids, operator.ID)
	}
	return ids
}
