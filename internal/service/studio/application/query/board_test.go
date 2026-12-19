package query_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

type fakeBoardReader struct {
	called    bool
	condition query.ListBoardsCondition
	rows      []query.BoardListRow
}

func (r *fakeBoardReader) list(_ context.Context, condition query.ListBoardsCondition) ([]query.BoardListRow, error) {
	r.called = true
	r.condition = condition
	return r.rows, nil
}

func TestBoardHandler_PassesNormalizedConditionToReader(t *testing.T) {
	reader := &fakeBoardReader{}
	after := query.BoardListCursor{SortName: "fire", BoardID: uuid.New()}
	encoded, err := pagination.EncodeCursor(after)
	require.NoError(t, err)
	availabilities := []readmodel.Availability{readmodel.AvailabilityAvailable}
	publications := []readmodel.Publication{readmodel.PublicationChanged}

	_, listErr := query.NewBoardHandler(reader.list, nil, nil).List(t.Context(), query.BoardFilter{NameContains: ptr("  Ｆi "), Availabilities: availabilities, Publications: publications}, ptr(10), &encoded)

	require.NoError(t, listErr)
	require.Equal(t, query.ListBoardsCondition{NameContains: "fi", Availabilities: availabilities, Publications: publications, After: &after, Limit: 11}, reader.condition)
}

// 誤りはまとめて返し、読み出しは呼ばない。名前の長さの上限はボードの名前のもの
func TestBoardHandler_RejectsInvalidInput(t *testing.T) {
	reader := &fakeBoardReader{}
	filter := query.BoardFilter{NameContains: ptr(strings.Repeat("あ", 51)), Availabilities: []readmodel.Availability{}, Publications: []readmodel.Publication{}}

	_, err := query.NewBoardHandler(reader.list, nil, nil).List(t.Context(), filter, ptr(0), nil)

	invalid, ok := input.AsErrors(err)
	require.True(t, ok)
	require.Equal(t, []input.Error{
		&input.OutOfRange{Field: "first", Min: 1, Max: 100}, &input.TooLong{Field: "filter.nameContains", Max: 50},
		&input.Required{Field: "filter.availabilities"}, &input.Required{Field: "filter.publications"},
	}, []input.Error(invalid))
	require.False(t, reader.called)
}

func TestBoardHandler_ReturnsBoardsWithCursorsAndNextPage(t *testing.T) {
	rows := []query.BoardListRow{boardRow("Apple"), boardRow("Banana"), boardRow("Cherry")}
	reader := &fakeBoardReader{rows: rows}

	connection, err := query.NewBoardHandler(reader.list, nil, nil).List(t.Context(), query.BoardFilter{}, ptr(2), nil)

	require.NoError(t, err)
	require.Len(t, connection.Edges, 2)
	require.Equal(t, rows[0].Board, connection.Edges[0].Node)
	require.Equal(t, rows[1].Board, connection.Edges[1].Node)
	encoded, err := pagination.EncodeCursor(rows[1].Cursor)
	require.NoError(t, err)
	require.Equal(t, encoded, connection.Edges[1].Cursor)
	require.True(t, connection.PageInfo.HasNextPage)
}

func TestBoardHandler_SizeRangeReturnsTheDefaultRuleBoardSpec(t *testing.T) {
	spec := studiorule.BoardSpec{Size: boardtest.SizeRange(t, 4, 16)}
	handler := query.NewBoardHandler(nil, nil, func(context.Context) (studiorule.BoardSpec, error) {
		return spec, nil
	})

	got, err := handler.SizeRange(t.Context())

	require.NoError(t, err)
	require.Equal(t, query.BoardSizeRange{Min: 4, Max: 16}, got)
}

func TestBoardHandler_SizeRangeReturnsTheReadError(t *testing.T) {
	readErr := errors.New("read failed")
	handler := query.NewBoardHandler(nil, nil, func(context.Context) (studiorule.BoardSpec, error) {
		return studiorule.BoardSpec{}, readErr
	})

	_, err := handler.SizeRange(t.Context())

	require.ErrorIs(t, err, readErr)
}

func boardRow(name string) query.BoardListRow {
	id := uuid.New()
	board := query.Board{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished}
	cursor := query.BoardListCursor{SortName: strings.ToLower(name), BoardID: id}
	return query.BoardListRow{Board: board, Cursor: cursor}
}
