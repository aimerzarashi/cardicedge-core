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

type fakeNPCMindsetReader struct {
	called    bool
	condition query.ListNPCMindsetsCondition
	rows      []query.NPCMindsetListRow
}

func (r *fakeNPCMindsetReader) list(_ context.Context, condition query.ListNPCMindsetsCondition) ([]query.NPCMindsetListRow, error) {
	r.called = true
	r.condition = condition
	return r.rows, nil
}

func TestNPCMindsetHandler_PassesNormalizedConditionToReader(t *testing.T) {
	reader := &fakeNPCMindsetReader{}
	after := query.NPCMindsetListCursor{SortName: "balance", NPCMindsetID: uuid.New()}
	encoded, err := pagination.EncodeCursor(after)
	require.NoError(t, err)
	availabilities := []readmodel.Availability{readmodel.AvailabilityAvailable}
	publications := []readmodel.Publication{readmodel.PublicationChanged}

	_, listErr := query.NewNPCMindsetHandler(reader.list, nil).List(t.Context(), query.NPCMindsetFilter{NameContains: ptr("  Ｂa "), Availabilities: availabilities, Publications: publications}, ptr(10), &encoded)

	require.NoError(t, listErr)
	require.Equal(t, query.ListNPCMindsetsCondition{NameContains: "ba", Availabilities: availabilities, Publications: publications, After: &after, Limit: 11}, reader.condition)
}

// 誤りはまとめて返し、読み出しは呼ばない。名前の長さの上限は思考パターンの名前のもの
func TestNPCMindsetHandler_RejectsInvalidInput(t *testing.T) {
	reader := &fakeNPCMindsetReader{}
	filter := query.NPCMindsetFilter{NameContains: ptr(strings.Repeat("あ", 21)), Availabilities: []readmodel.Availability{}, Publications: []readmodel.Publication{}}

	_, err := query.NewNPCMindsetHandler(reader.list, nil).List(t.Context(), filter, ptr(0), nil)

	invalid, ok := input.AsErrors(err)
	require.True(t, ok)
	require.Equal(t, []input.Error{
		&input.OutOfRange{Field: "first", Min: 1, Max: 100}, &input.TooLong{Field: "filter.nameContains", Max: 20},
		&input.Required{Field: "filter.availabilities"}, &input.Required{Field: "filter.publications"},
	}, []input.Error(invalid))
	require.False(t, reader.called)
}

func TestNPCMindsetHandler_ReturnsNPCMindsetsWithCursorsAndNextPage(t *testing.T) {
	rows := []query.NPCMindsetListRow{npcMindsetRow("Apple"), npcMindsetRow("Banana"), npcMindsetRow("Cherry")}
	reader := &fakeNPCMindsetReader{rows: rows}

	connection, err := query.NewNPCMindsetHandler(reader.list, nil).List(t.Context(), query.NPCMindsetFilter{}, ptr(2), nil)

	require.NoError(t, err)
	require.Len(t, connection.Edges, 2)
	require.Equal(t, rows[0].NPCMindset, connection.Edges[0].Node)
	require.Equal(t, rows[1].NPCMindset, connection.Edges[1].Node)
	encoded, err := pagination.EncodeCursor(rows[1].Cursor)
	require.NoError(t, err)
	require.Equal(t, encoded, connection.Edges[1].Cursor)
	require.True(t, connection.PageInfo.HasNextPage)
}

func npcMindsetRow(name string) query.NPCMindsetListRow {
	id := uuid.New()
	npcMindset := query.NPCMindset{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished}
	cursor := query.NPCMindsetListCursor{SortName: strings.ToLower(name), NPCMindsetID: id}
	return query.NPCMindsetListRow{NPCMindset: npcMindset, Cursor: cursor}
}
