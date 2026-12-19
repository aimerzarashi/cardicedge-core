package query_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

type fakeStarterSetReader struct {
	called    bool
	condition query.ListStarterSetsCondition
	rows      []query.StarterSetListRow
}

func (r *fakeStarterSetReader) list(_ context.Context, condition query.ListStarterSetsCondition) ([]query.StarterSetListRow, error) {
	r.called = true
	r.condition = condition
	return r.rows, nil
}

func TestStarterSetHandler_PassesNormalizedConditionToReader(t *testing.T) {
	reader := &fakeStarterSetReader{}
	after := query.StarterSetListCursor{SortName: "starter", StarterSetID: uuid.New()}
	encoded, err := pagination.EncodeCursor(after)
	require.NoError(t, err)
	availabilities := []readmodel.Availability{readmodel.AvailabilityAvailable}
	publications := []readmodel.Publication{readmodel.PublicationChanged}

	_, listErr := query.NewStarterSetHandler(reader.list, nil).List(t.Context(), query.StarterSetFilter{NameContains: ptr("  Ｓt "), Availabilities: availabilities, Publications: publications}, ptr(10), &encoded)

	require.NoError(t, listErr)
	require.Equal(t, query.ListStarterSetsCondition{NameContains: "st", Availabilities: availabilities, Publications: publications, After: &after, Limit: 11}, reader.condition)
}

// 誤りはまとめて返し、読み出しは呼ばない。名前の長さの上限はスターターセットの名前のもの
func TestStarterSetHandler_RejectsInvalidInput(t *testing.T) {
	reader := &fakeStarterSetReader{}
	filter := query.StarterSetFilter{NameContains: ptr(strings.Repeat("あ", 21)), Availabilities: []readmodel.Availability{}, Publications: []readmodel.Publication{}}

	_, err := query.NewStarterSetHandler(reader.list, nil).List(t.Context(), filter, ptr(0), nil)

	invalid, ok := input.AsErrors(err)
	require.True(t, ok)
	require.Equal(t, []input.Error{
		&input.OutOfRange{Field: "first", Min: 1, Max: 100}, &input.TooLong{Field: "filter.nameContains", Max: 20},
		&input.Required{Field: "filter.availabilities"}, &input.Required{Field: "filter.publications"},
	}, []input.Error(invalid))
	require.False(t, reader.called)
}

func TestStarterSetHandler_ReturnsStarterSetsWithCursorsAndNextPage(t *testing.T) {
	rows := []query.StarterSetListRow{starterSetRow("Apple"), starterSetRow("Banana"), starterSetRow("Cherry")}
	reader := &fakeStarterSetReader{rows: rows}

	connection, err := query.NewStarterSetHandler(reader.list, nil).List(t.Context(), query.StarterSetFilter{}, ptr(2), nil)

	require.NoError(t, err)
	require.Len(t, connection.Edges, 2)
	require.Equal(t, rows[0].StarterSet, connection.Edges[0].Node)
	require.Equal(t, rows[1].StarterSet, connection.Edges[1].Node)
	encoded, err := pagination.EncodeCursor(rows[1].Cursor)
	require.NoError(t, err)
	require.Equal(t, encoded, connection.Edges[1].Cursor)
	require.True(t, connection.PageInfo.HasNextPage)
}

func starterSetRow(name string) query.StarterSetListRow {
	id := uuid.New()
	starterSet := query.StarterSet{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished}
	cursor := query.StarterSetListCursor{SortName: strings.ToLower(name), StarterSetID: id}
	return query.StarterSetListRow{StarterSet: starterSet, Cursor: cursor}
}
