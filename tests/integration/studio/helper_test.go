package studio_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

// 認証のテストは、入口を通ったかを __typename で見る（オペレーターでなければ ForbiddenError、オペレーターなら OperatorConnection）。
// me にしないのは、登録の直後は自分の行がまだ投影されておらず、待てば直るエラーになるため
const operatorsTypenameQuery = `query {
	operators(first: 1) {
		__typename
	}
}`

const operatorFields = `id registeredAt updatedAt emails { email registeredAt } subjects { email issuer subject linkedAt }`

const meQuery = `query {
	me {
		__typename
		... on Operator { ` + operatorFields + ` }
	}
}`

const operatorsQuery = `query ($first: Int, $after: String) {
	operators(first: $first, after: $after) {
		__typename
		... on OperatorConnection {
			edges { cursor node { ` + operatorFields + ` } }
			pageInfo { hasNextPage hasPreviousPage startCursor endCursor }
		}
		... on ValidationErrors { errors { __typename field ... on FieldOutOfRange { min max } } }
	}
}`

// 紐づけと登録が投影されるまで待ち、ログイン中のオペレーターを返す（投影の前は、待てば直るエラーになる）
func waitMe(t *testing.T, token string) map[string]any {
	t.Helper()
	var me map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		me, err = client.TryData(t.Context(), token, meQuery, nil, "me")
		if assert.NoError(c, err) {
			assert.Equal(c, "Operator", me["__typename"])
			assert.Len(c, me["subjects"], 1)
		}
	})
	return me
}

func listOperators(t *testing.T, token string, first int, after any) map[string]any {
	t.Helper()
	result := client.Data(t, token, operatorsQuery, map[string]any{"first": first, "after": after}, "operators")
	require.Equal(t, "OperatorConnection", result["__typename"])
	return result
}

func edgeNodes(connection map[string]any) []map[string]any {
	edges := connection["edges"].([]any)
	nodes := make([]map[string]any, 0, len(edges))
	for _, edge := range edges {
		nodes = append(nodes, edge.(map[string]any)["node"].(map[string]any))
	}
	return nodes
}
