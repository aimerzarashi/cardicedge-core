package query_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

func TestGameRuleHandler_ListRejectsInvalidPaging(t *testing.T) {
	zero := 0
	invalidCursor := "invalid"
	tests := []struct {
		name  string
		first *int
		after *string
		want  input.Error
	}{
		{name: "first_out_of_range", first: &zero, want: &input.OutOfRange{Field: "first", Min: 1, Max: 100}},
		{name: "invalid_cursor", after: &invalidCursor, want: &input.InvalidFormat{Field: "after"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := query.NewGameRuleHandler(func(context.Context, query.ListRulesCondition) ([]query.GameRuleListRow, error) {
				t.Fatal("must not read with invalid paging")
				return nil, nil
			}, nil)

			_, err := handler.List(t.Context(), tt.first, tt.after)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, []input.Error{tt.want}, []input.Error(invalid))
		})
	}
}

// 1 件多く読んで、次のページがあるかを決める
func TestGameRuleHandler_ListReadsOneMoreRowForTheNextPage(t *testing.T) {
	first := 1
	ruleA := query.GameRule{Name: "a"}
	ruleB := query.GameRule{Name: "b"}
	cursorA := query.RuleListCursor{SortName: "a", RuleID: uuid.New()}
	cursorB := query.RuleListCursor{SortName: "b", RuleID: uuid.New()}
	rows := []query.GameRuleListRow{{GameRule: ruleA, Cursor: cursorA}, {GameRule: ruleB, Cursor: cursorB}}
	var limit int
	handler := query.NewGameRuleHandler(func(_ context.Context, condition query.ListRulesCondition) ([]query.GameRuleListRow, error) {
		limit = condition.Limit
		return rows, nil
	}, nil)

	got, err := handler.List(t.Context(), &first, nil)

	require.NoError(t, err)
	require.Equal(t, 2, limit)
	require.Len(t, got.Edges, 1)
	require.Equal(t, "a", got.Edges[0].Node.Name)
	require.True(t, got.PageInfo.HasNextPage)
}
