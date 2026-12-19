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

// プリセットデッキと NPC のデッキの一覧は同じ決まりなので、両方のハンドラーを同じ表で確かめる
type deckLister func(ctx context.Context, list query.ListDecksFunc, filter query.DeckFilter, first *int, after *string) (pagination.Connection[query.Deck], error)

func deckListers() map[string]deckLister {
	return map[string]deckLister{
		"preset_deck": func(ctx context.Context, list query.ListDecksFunc, filter query.DeckFilter, first *int, after *string) (pagination.Connection[query.Deck], error) {
			return query.NewPresetDeckHandler(list, nil).List(ctx, filter, first, after)
		},
		"npc_deck": func(ctx context.Context, list query.ListDecksFunc, filter query.DeckFilter, first *int, after *string) (pagination.Connection[query.Deck], error) {
			return query.NewNPCDeckHandler(list, nil).List(ctx, filter, first, after)
		},
	}
}

type fakeDeckReader struct {
	called    bool
	condition query.ListDecksCondition
	rows      []query.DeckListRow
}

func (r *fakeDeckReader) list(_ context.Context, condition query.ListDecksCondition) ([]query.DeckListRow, error) {
	r.called = true
	r.condition = condition
	return r.rows, nil
}

func TestDeckHandler_PassesNormalizedConditionToReader(t *testing.T) {
	for name, list := range deckListers() {
		t.Run(name, func(t *testing.T) {
			reader := &fakeDeckReader{}
			after := query.DeckListCursor{SortName: "fire", DeckID: uuid.New()}
			encoded, err := pagination.EncodeCursor(after)
			require.NoError(t, err)
			availabilities := []readmodel.Availability{readmodel.AvailabilityAvailable}
			publications := []readmodel.Publication{readmodel.PublicationChanged}

			_, listErr := list(t.Context(), reader.list, query.DeckFilter{NameContains: ptr("  Ｆi "), Availabilities: availabilities, Publications: publications}, ptr(10), &encoded)

			require.NoError(t, listErr)
			require.Equal(t, query.ListDecksCondition{NameContains: "fi", Availabilities: availabilities, Publications: publications, After: &after, Limit: 11}, reader.condition)
		})
	}
}

func TestDeckHandler_RejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		filter func() query.DeckFilter
		first  *int
		after  *string
		want   []input.Error
	}{
		{name: "first_out_of_range", first: ptr(0), want: []input.Error{&input.OutOfRange{Field: "first", Min: 1, Max: 100}}},
		{name: "after_not_a_cursor", after: ptr("not-a-cursor"), want: []input.Error{&input.InvalidFormat{Field: "after"}}},
		{
			name: "blank_name_contains",
			filter: func() query.DeckFilter {
				return query.DeckFilter{NameContains: ptr("  ")}
			},
			want: []input.Error{&input.Required{Field: "filter.nameContains"}},
		},
		{
			name: "too_long_name_contains",
			filter: func() query.DeckFilter {
				return query.DeckFilter{NameContains: ptr(strings.Repeat("あ", 51))}
			},
			want: []input.Error{&input.TooLong{Field: "filter.nameContains", Max: 50}},
		},
		{
			name: "empty_availabilities",
			filter: func() query.DeckFilter {
				return query.DeckFilter{Availabilities: []readmodel.Availability{}}
			},
			want: []input.Error{&input.Required{Field: "filter.availabilities"}},
		},
		{
			name: "empty_publications",
			filter: func() query.DeckFilter {
				return query.DeckFilter{Publications: []readmodel.Publication{}}
			},
			want: []input.Error{&input.Required{Field: "filter.publications"}},
		},
		{
			name: "all_at_once",
			filter: func() query.DeckFilter {
				return query.DeckFilter{
					NameContains:   ptr(""),
					Availabilities: []readmodel.Availability{},
					Publications:   []readmodel.Publication{},
				}
			},
			first: ptr(0),
			want: []input.Error{
				&input.OutOfRange{Field: "first", Min: 1, Max: 100}, &input.Required{Field: "filter.nameContains"},
				&input.Required{Field: "filter.availabilities"}, &input.Required{Field: "filter.publications"},
			},
		},
	}
	for name, list := range deckListers() {
		for _, tt := range tests {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				reader := &fakeDeckReader{}
				filter := query.DeckFilter{}
				if tt.filter != nil {
					filter = tt.filter()
				}

				_, err := list(t.Context(), reader.list, filter, tt.first, tt.after)

				invalid, ok := input.AsErrors(err)
				require.True(t, ok)
				require.Equal(t, tt.want, []input.Error(invalid))
				require.False(t, reader.called)
			})
		}
	}
}

func TestDeckHandler_ReturnsDecksWithCursorsAndNextPage(t *testing.T) {
	for name, list := range deckListers() {
		t.Run(name, func(t *testing.T) {
			rows := []query.DeckListRow{deckRow("Apple"), deckRow("Banana"), deckRow("Cherry")}
			reader := &fakeDeckReader{rows: rows}

			connection, err := list(t.Context(), reader.list, query.DeckFilter{}, ptr(2), nil)

			require.NoError(t, err)
			require.Len(t, connection.Edges, 2)
			require.Equal(t, rows[0].Deck, connection.Edges[0].Node)
			require.Equal(t, rows[1].Deck, connection.Edges[1].Node)
			encoded, err := pagination.EncodeCursor(rows[1].Cursor)
			require.NoError(t, err)
			require.Equal(t, encoded, connection.Edges[1].Cursor)
			require.True(t, connection.PageInfo.HasNextPage)
		})
	}
}

func deckRow(name string) query.DeckListRow {
	id := uuid.New()
	deck := query.Deck{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished}
	cursor := query.DeckListCursor{SortName: strings.ToLower(name), DeckID: id}
	return query.DeckListRow{Deck: deck, Cursor: cursor}
}
