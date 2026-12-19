package studio_test

import (
	"fmt"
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

const registerCreatureMutation = `mutation ($input: RegisterCreatureInput!) {
	registerCreature(input: $input) {
		__typename
		... on RegisterCreatureSuccess { creature { id name availability publication revision registeredAt updatedAt } }
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } } }
	}
}`

const registerItemMutation = `mutation ($input: RegisterItemInput!) {
	registerItem(input: $input) {
		__typename
		... on RegisterItemSuccess { item { id name availability publication category effects { __typename kind } allowedEffectKinds revision registeredAt updatedAt } }
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } } }
	}
}`

const registerSpellMutation = `mutation ($input: RegisterSpellInput!) {
	registerSpell(input: $input) {
		__typename
		... on RegisterSpellSuccess { spell { id name availability publication revision registeredAt updatedAt } }
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } } }
	}
}`

func registerCreature(t *testing.T, token, name string) map[string]any {
	t.Helper()
	return client.Data(t, token, registerCreatureMutation, map[string]any{"input": map[string]any{"name": name}}, "registerCreature")
}

func registerItem(t *testing.T, token, name string) map[string]any {
	t.Helper()
	return client.Data(t, token, registerItemMutation, map[string]any{"input": map[string]any{"name": name}}, "registerItem")
}

func registerSpell(t *testing.T, token, name string) map[string]any {
	t.Helper()
	return client.Data(t, token, registerSpellMutation, map[string]any{"input": map[string]any{"name": name}}, "registerSpell")
}

const changeCardAvailabilityMutation = `mutation ($input: ChangeCardAvailabilityInput!) {
	changeCardAvailability(input: $input) {
		__typename
		... on ChangeCardAvailabilitySuccess { id revision }
	}
}`

const masterReferenceFields = `{ kind id name }`

const publishMastersMutation = `mutation ($input: PublishMastersInput!) {
	publishMasters(input: $input) {
		__typename
		... on PublishMastersSuccess {
			results {
				kind id
				outcome {
					__typename
					... on MasterPublished { revision }
					... on MasterPublishRefused {
						problems {
							__typename
							... on DeckTotalCardCountMismatchedProblem { totalCount requiredCount }
							... on DeckCardDuplicatesExceededProblem { maxCount cards ` + masterReferenceFields + ` }
							... on AssignmentMissingProblem { kind }
							... on ReferencesUnavailableProblem { references ` + masterReferenceFields + ` }
							... on ReferencesUnpublishedProblem { references ` + masterReferenceFields + ` }
							... on BaseCountProblem { positions { x y } }
							... on UnreachableTilesProblem { positions { x y } }
							... on UnpairedTilesProblem { positions { x y } }
						}
					}
				}
			}
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const changeCardCostMutation = `mutation ($input: ChangeCardCostInput!) {
	changeCardCost(input: $input) {
		__typename
		... on ChangeCardCostSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooSmall { min } } }
	}
}`

const changeSpellEffectMutation = `mutation ($input: ChangeSpellEffectInput!) {
	changeSpellEffect(input: $input) {
		__typename
		... on ChangeSpellEffectSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooSmall { min } } }
	}
}`

// 公開の操作の入力の 1 件
func publishRequest(kind string, master map[string]any) map[string]any {
	return map[string]any{"kind": kind, "id": master["id"], "revision": master["revision"]}
}

// まとめて公開し、公開した順の結果（{kind, id, outcome}）を返す
func publishMasters(t *testing.T, token string, masters ...map[string]any) []map[string]any {
	t.Helper()
	result := client.Data(t, token, publishMastersMutation, map[string]any{"input": map[string]any{"masters": masters}}, "publishMasters")
	require.Equal(t, "PublishMastersSuccess", result["__typename"])
	results := []map[string]any{}
	for _, published := range result["results"].([]any) {
		results = append(results, published.(map[string]any))
	}
	return results
}

// 1 件だけ公開し、その結果（outcome）を返す
func publishMaster(t *testing.T, token, kind string, master map[string]any) map[string]any {
	t.Helper()
	results := publishMasters(t, token, publishRequest(kind, master))
	require.Len(t, results, 1)
	return results[0]["outcome"].(map[string]any)
}

// 公開できる前提のマスタを公開し、次の操作に渡せる {id, revision} を返す
func requirePublished(t *testing.T, token, kind string, master map[string]any) map[string]any {
	t.Helper()
	outcome := publishMaster(t, token, kind, master)
	require.Equal(t, "MasterPublished", outcome["__typename"])
	return map[string]any{"id": master["id"], "revision": outcome["revision"]}
}

func changeCardAvailability(t *testing.T, token string, card map[string]any, availability string) map[string]any {
	t.Helper()
	input := map[string]any{"id": card["id"], "revision": card["revision"], "availability": availability}
	return client.Data(t, token, changeCardAvailabilityMutation, map[string]any{"input": input}, "changeCardAvailability")
}

func changeCardCost(t *testing.T, token string, id, revision any, cost int) map[string]any {
	t.Helper()
	return client.Data(t, token, changeCardCostMutation, map[string]any{"input": map[string]any{"id": id, "revision": revision, "cost": cost}}, "changeCardCost")
}

func changeSpellEffect(t *testing.T, token string, id, revision, effect any) map[string]any {
	t.Helper()
	return client.Data(t, token, changeSpellEffectMutation, map[string]any{"input": map[string]any{"id": id, "revision": revision, "effect": effect}}, "changeSpellEffect")
}

func registerPublishedCreature(t *testing.T, token, name string) map[string]any {
	t.Helper()
	return requirePublished(t, token, "CARD", registerCreature(t, token, name)["creature"].(map[string]any))
}

func registerPublishedSpell(t *testing.T, token, name string) map[string]any {
	t.Helper()
	registered := registerSpell(t, token, name)["spell"].(map[string]any)
	// 効果の無いスペルは公開できないので、先に効果を入れる
	effective := changeSpellEffect(t, token, registered["id"], registered["revision"], map[string]any{"drawCards": map[string]any{"count": 1}})
	return requirePublished(t, token, "CARD", effective)
}

func cardCount(cardID any, count int) map[string]any {
	return map[string]any{"cardId": cardID, "count": count}
}

// 次の操作の入力に渡せるよう、{id, revision} に直す
func ref(result map[string]any) map[string]any {
	return map[string]any{"id": result["id"], "revision": result["revision"]}
}

// カードでない entity の公開用の ID。registerGameRule で作ったルールの ID で代える
func registerNonCardID(t *testing.T, token string) any {
	t.Helper()
	return registerGameRule(t, token)["id"]
}

// 登録した直後のカードの id と revision。種類によらず同じ操作で公開・使用可否を変えられることを、3 種類で確かめる
func registerEachKind(t *testing.T, token, id string) map[string]map[string]any {
	t.Helper()
	return map[string]map[string]any{
		"creature": registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any),
		"item":     registerItem(t, token, "ポーション-"+id)["item"].(map[string]any),
		"spell":    registerSpell(t, token, "ファイアボール-"+id)["spell"].(map[string]any),
	}
}

const cardsQuery = `query ($filter: CardFilter, $first: Int, $after: String) {
	cards(filter: $filter, first: $first, after: $after) {
		__typename
		... on CardConnection {
			edges { cursor node { __typename id name availability publication cost rarity revision registeredAt updatedAt } }
			pageInfo { hasNextPage hasPreviousPage startCursor endCursor }
		}
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } ... on FieldOutOfRange { min max } } }
	}
}`

func listCards(t *testing.T, token string, variables map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, cardsQuery, variables, "cards")
}

// 投影されるまで待ち、名前に id を含むカードが want 件そろった一覧を返す
func waitCards(t *testing.T, token, id string, want int) map[string]any {
	t.Helper()
	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, cardsQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "cards")
		if assert.NoError(c, err) {
			assert.Len(c, connection["edges"], want)
		}
	})
	return connection
}

// edges の node の名前を並べる
func cardNames(connection map[string]any) []string {
	names := []string{}
	for _, edge := range connection["edges"].([]any) {
		names = append(names, edge.(map[string]any)["node"].(map[string]any)["name"].(string))
	}
	return names
}

// 合計がちょうど 40 枚になる、公開したクリーチャー 10 種類と、4 枚ずつの枚数を作る
func fullCards(t *testing.T, token, name string) ([]map[string]any, []map[string]any) {
	t.Helper()
	creatures := []map[string]any{}
	cards := []map[string]any{}
	for i := range 10 {
		creature := registerPublishedCreature(t, token, fmt.Sprintf("c%d-%s", i, name))
		creatures = append(creatures, creature)
		cards = append(cards, cardCount(creature["id"], 4))
	}
	return creatures, cards
}
