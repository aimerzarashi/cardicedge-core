package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

func TestOperatorWriter_GetReturnsUpsertedOperatorByInternalID(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newOperatorIdentifier(t, ctx)
	writer := repository.NewOperatorWriter(ids)
	operatorID, publicID, err := ids.Issue(ctx)
	require.NoError(t, err)
	// DB の時刻はマイクロ秒までなので、読み戻した時刻と比べられるようにそろえる
	registeredAt := time.Now().UTC().Truncate(time.Microsecond)
	updatedAt := registeredAt.Add(time.Minute)
	metadata := readmodel.OperatorMetadata{
		RegisteredAt: registeredAt,
		UpdatedAt:    updatedAt,
		Emails:       []readmodel.OperatorEmail{{Email: "a@example.com", RegisteredAt: registeredAt}},
		Subjects:     []readmodel.OperatorSubject{{Email: "a@example.com", Issuer: "https://studio.example.com", Subject: "s", LinkedAt: updatedAt}},
	}
	state := readmodel.Operator{
		OperatorID:   publicID,
		RegisteredAt: registeredAt,
		UpdatedAt:    updatedAt,
		Metadata:     metadata,
	}
	require.NoError(t, writer.Upsert(ctx, state))

	got, err := writer.Get(ctx, operatorID)

	require.NoError(t, err)
	require.True(t, got.RegisteredAt.Equal(registeredAt))
	require.True(t, got.UpdatedAt.Equal(updatedAt))
	// 列の時刻は DB の時間帯で読み戻るので、比べた後に metadata と同じ UTC にそろえて全体を比べる
	got.RegisteredAt, got.UpdatedAt = registeredAt, updatedAt
	require.Equal(t, state, got)
}

func TestOperatorWriter_GetRejectsOperatorNotProjected(t *testing.T) {
	ctx := rdbtest.Tx(t)
	ids := newOperatorIdentifier(t, ctx)
	writer := repository.NewOperatorWriter(ids)
	operatorID, _, err := ids.Issue(ctx)
	require.NoError(t, err)

	_, getErr := writer.Get(ctx, operatorID)

	require.ErrorIs(t, getErr, repository.ErrOperatorNotProjected)
}

func newOperatorIdentifier(t *testing.T, ctx context.Context) domain.Identifier[operator.ID] {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	return identifier.New(registry, operator.NewID)
}
