package query_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

func TestOperatorHandler_ListReadsFirstPageAsOfNow(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 123456789, time.UTC)
	asOf := now.Truncate(time.Microsecond)
	rows := []query.Operator{{ID: uuid.New(), UpdatedAt: asOf.Add(-time.Minute)}}
	fake := &fakeOperatorReader{rows: rows}
	handler := fake.handler(now)

	connection, err := handler.List(t.Context(), nil, nil)

	require.NoError(t, err)
	require.Equal(t, asOf, fake.condition.AsOf)
	require.Nil(t, fake.condition.After)
	require.Len(t, connection.Edges, 1)
	cursor, err := pagination.DecodeCursor[query.OperatorListCursor](connection.Edges[0].Cursor)
	require.NoError(t, err)
	require.Equal(t, query.OperatorListCursor{AsOf: asOf, UpdatedAt: rows[0].UpdatedAt, OperatorID: rows[0].ID}, cursor)
}

func TestOperatorHandler_ListReadsNextPageAsOfCursor(t *testing.T) {
	asOf := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	after := query.OperatorListCursor{AsOf: asOf, UpdatedAt: asOf.Add(-time.Hour), OperatorID: uuid.New()}
	encoded, err := pagination.EncodeCursor(after)
	require.NoError(t, err)
	fake := &fakeOperatorReader{}
	handler := fake.handler(asOf.Add(24 * time.Hour))

	_, listErr := handler.List(t.Context(), nil, &encoded)

	require.NoError(t, listErr)
	require.Equal(t, asOf, fake.condition.AsOf)
	require.Equal(t, &after, fake.condition.After)
}

func TestOperatorHandler_ListRejectsInvalidPage(t *testing.T) {
	first := 0
	malformed := "not-a-cursor"
	fake := &fakeOperatorReader{}
	handler := fake.handler(time.Now())

	_, err := handler.List(t.Context(), &first, &malformed)

	invalid, ok := input.AsErrors(err)
	require.True(t, ok)
	fields := make([]string, 0, len(invalid))
	for _, e := range invalid {
		fields = append(fields, e.InputField())
	}
	require.Equal(t, []string{"first", "after"}, fields)
	require.False(t, fake.listed)
}

func TestOperatorHandler_MeReadsOperatorByPublicID(t *testing.T) {
	operatorID, err := operator.NewID(42)
	require.NoError(t, err)
	publicID := uuid.New()
	fake := &fakeOperatorReader{publicIDs: map[operator.ID]uuid.UUID{operatorID: publicID}}
	handler := fake.handler(time.Now())

	got, err := handler.Me(authentication.WithOperator(t.Context(), operatorID))

	require.NoError(t, err)
	require.Equal(t, publicID, got.ID)
}

func TestOperatorHandler_MeRejectsContextWithoutOperator(t *testing.T) {
	fake := &fakeOperatorReader{}
	handler := fake.handler(time.Now())

	_, err := handler.Me(t.Context())

	require.ErrorIs(t, err, query.ErrNoOperatorInContext)
}

// 読み出しの関数を記録つきで差し替える
type fakeOperatorReader struct {
	rows      []query.Operator
	publicIDs map[operator.ID]uuid.UUID
	listed    bool
	condition query.ListOperatorsCondition
}

func (f *fakeOperatorReader) handler(now time.Time) *query.OperatorHandler {
	return query.NewOperatorHandler(f.list, f.get, f.publicID, func() time.Time { return now })
}

func (f *fakeOperatorReader) list(_ context.Context, condition query.ListOperatorsCondition) ([]query.Operator, error) {
	f.listed = true
	f.condition = condition
	return f.rows, nil
}

func (f *fakeOperatorReader) get(_ context.Context, operatorID uuid.UUID) (query.Operator, error) {
	return query.Operator{ID: operatorID}, nil
}

func (f *fakeOperatorReader) publicID(_ context.Context, operatorID operator.ID) (uuid.UUID, error) {
	return f.publicIDs[operatorID], nil
}
