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

type fakeNPCAvatarReader struct {
	called    bool
	condition query.ListNPCAvatarsCondition
	rows      []query.NPCAvatarListRow
}

func (r *fakeNPCAvatarReader) list(_ context.Context, condition query.ListNPCAvatarsCondition) ([]query.NPCAvatarListRow, error) {
	r.called = true
	r.condition = condition
	return r.rows, nil
}

func TestNPCAvatarHandler_PassesNormalizedConditionToReader(t *testing.T) {
	reader := &fakeNPCAvatarReader{}
	after := query.NPCAvatarListCursor{SortName: "gorigan", NPCAvatarID: uuid.New()}
	encoded, err := pagination.EncodeCursor(after)
	require.NoError(t, err)
	availabilities := []readmodel.Availability{readmodel.AvailabilityAvailable}
	publications := []readmodel.Publication{readmodel.PublicationChanged}

	_, listErr := query.NewNPCAvatarHandler(reader.list, nil).List(t.Context(), query.NPCAvatarFilter{NameContains: ptr("  Ｇo "), Availabilities: availabilities, Publications: publications}, ptr(10), &encoded)

	require.NoError(t, listErr)
	require.Equal(t, query.ListNPCAvatarsCondition{NameContains: "go", Availabilities: availabilities, Publications: publications, After: &after, Limit: 11}, reader.condition)
}

// 誤りはまとめて返し、読み出しは呼ばない。名前の長さの上限は NPC のアバターの名前のもの
func TestNPCAvatarHandler_RejectsInvalidInput(t *testing.T) {
	reader := &fakeNPCAvatarReader{}
	filter := query.NPCAvatarFilter{NameContains: ptr(strings.Repeat("あ", 21)), Availabilities: []readmodel.Availability{}, Publications: []readmodel.Publication{}}

	_, err := query.NewNPCAvatarHandler(reader.list, nil).List(t.Context(), filter, ptr(0), nil)

	invalid, ok := input.AsErrors(err)
	require.True(t, ok)
	require.Equal(t, []input.Error{
		&input.OutOfRange{Field: "first", Min: 1, Max: 100}, &input.TooLong{Field: "filter.nameContains", Max: 20},
		&input.Required{Field: "filter.availabilities"}, &input.Required{Field: "filter.publications"},
	}, []input.Error(invalid))
	require.False(t, reader.called)
}

func TestNPCAvatarHandler_ReturnsNPCAvatarsWithCursorsAndNextPage(t *testing.T) {
	rows := []query.NPCAvatarListRow{npcAvatarRow("Apple"), npcAvatarRow("Banana"), npcAvatarRow("Cherry")}
	reader := &fakeNPCAvatarReader{rows: rows}

	connection, err := query.NewNPCAvatarHandler(reader.list, nil).List(t.Context(), query.NPCAvatarFilter{}, ptr(2), nil)

	require.NoError(t, err)
	require.Len(t, connection.Edges, 2)
	require.Equal(t, rows[0].NPCAvatar, connection.Edges[0].Node)
	require.Equal(t, rows[1].NPCAvatar, connection.Edges[1].Node)
	encoded, err := pagination.EncodeCursor(rows[1].Cursor)
	require.NoError(t, err)
	require.Equal(t, encoded, connection.Edges[1].Cursor)
	require.True(t, connection.PageInfo.HasNextPage)
}

func npcAvatarRow(name string) query.NPCAvatarListRow {
	id := uuid.New()
	npcAvatar := query.NPCAvatar{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished}
	cursor := query.NPCAvatarListCursor{SortName: strings.ToLower(name), NPCAvatarID: id}
	return query.NPCAvatarListRow{NPCAvatar: npcAvatar, Cursor: cursor}
}
