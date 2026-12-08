package query_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

// 起動時に登録する既定の名前「標準」を、比べ方をそろえて引く
func TestGameRulesHandler_GetDefaultReadsTheDefaultName(t *testing.T) {
	var requested string
	handler := query.NewGameRulesHandler(func(_ context.Context, normalizedName string) (query.GameRules, error) {
		requested = normalizedName
		return query.GameRules{Name: "標準"}, nil
	})

	got, err := handler.GetDefault(t.Context())

	require.NoError(t, err)
	require.Equal(t, "標準", requested)
	require.Equal(t, "標準", got.Name)
}
