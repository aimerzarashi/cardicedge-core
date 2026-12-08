package studio_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

func TestMe_ReturnsLinkedOperatorFromReadModel(t *testing.T) {
	t.Parallel()
	id := testhelper.UniqueID(t)
	email, subject := "operator-"+id+"@example.com", "operator-"+id
	registered := operators.Register(t, email)

	me := waitMe(t, key.Sign(t, idptest.VerifiedClaims(subject, email)))

	require.Equal(t, operators.PublicID(t, registered).String(), me["id"])
	emails := me["emails"].([]any)
	require.Len(t, emails, 1)
	require.Equal(t, email, emails[0].(map[string]any)["email"])
	linked := me["subjects"].([]any)[0].(map[string]any)
	require.Equal(t, email, linked["email"])
	require.Equal(t, idptest.Issuer, linked["issuer"])
	require.Equal(t, subject, linked["subject"])
	// 紐づけも変わったことに数える
	require.Equal(t, linked["linkedAt"], me["updatedAt"])
}

// 続きのページは最初のページを読んだ時点で読むので、読んでいる間に変わったオペレーターは重ならず、読み直すまで出ない
func TestOperators_PagesAsOfFirstPage(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	waitMe(t, token)
	firstPage := listOperators(t, token, 1, nil)
	later := operators.Token(t)
	laterID := waitMe(t, later)["id"]

	pages := readAllPages(t, token, firstPage)

	seen := map[any]bool{}
	for i, node := range pages {
		require.False(t, seen[node["id"]])
		seen[node["id"]] = true
		if i > 0 {
			require.False(t, parseTime(t, node["updatedAt"]).After(parseTime(t, pages[i-1]["updatedAt"])))
		}
	}
	require.False(t, seen[laterID])
	reread := map[any]bool{}
	for _, node := range readAllPages(t, token, listOperators(t, token, 100, nil)) {
		reread[node["id"]] = true
	}
	require.True(t, reread[laterID])
}

// 最初のページから hasNextPage が無くなるまで続きを読み、並びのままつなげる
func readAllPages(t *testing.T, token string, connection map[string]any) []map[string]any {
	t.Helper()
	var nodes []map[string]any
	for {
		nodes = append(nodes, edgeNodes(connection)...)
		pageInfo := connection["pageInfo"].(map[string]any)
		if !pageInfo["hasNextPage"].(bool) {
			return nodes
		}
		connection = listOperators(t, token, 100, pageInfo["endCursor"])
	}
}

func TestOperators_ReturnsValidationErrorsForInvalidPage(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	result := client.Data(t, token, operatorsQuery, map[string]any{"first": 0, "after": "not-a-cursor"}, "operators")

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{
		map[string]any{"__typename": "FieldOutOfRange", "field": "first", "min": float64(1), "max": float64(100)},
		map[string]any{"__typename": "FieldInvalidFormat", "field": "after"},
	}, result["errors"])
}

func TestOperators_RejectsNonOperator(t *testing.T) {
	t.Parallel()

	result := client.Data(t, key.Sign(t, idptest.ValidClaims("user-"+testhelper.UniqueID(t))), operatorsQuery, nil, "operators")

	require.Equal(t, "ForbiddenError", result["__typename"])
}

func parseTime(t *testing.T, value any) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value.(string))
	require.NoError(t, err)
	return parsed
}
