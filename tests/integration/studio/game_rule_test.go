package studio_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const gameRuleFields = `id name revision
	playerSpec { maxDecks maxAvatars }
	matchSpec {
		totalCardCount maxCardDuplicates minPlayers maxPlayers maxHandCards startingHandCards
		rewardCardsByRank landLevelMultipliers chainMultipliers tollPercentage relinquishPercentage
		terrainBonusPerLevel adjacentTerritoryBonus lapHitPointsRecovery landElementChangeMultiplier multiLandElementChangeMultiplier
	}`

const gameRuleQuery = `query ($id: UUID!) {
	gameRule(id: $id) {
		__typename
		... on GameRule { ` + gameRuleFields + ` }
	}
}`

const gameRulesQuery = `query ($first: Int, $after: String) {
	gameRules(first: $first, after: $after) {
		__typename
		... on GameRuleConnection { edges { cursor node { id name } } pageInfo { hasNextPage endCursor } }
		... on ValidationErrors { errors { __typename field } }
	}
}`

const registerGameRuleMutation = `mutation ($input: RegisterGameRuleInput!) {
	registerGameRule(input: $input) {
		__typename
		... on RegisterGameRuleSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } } }
	}
}`

const changeGameRulePlayerSpecMutation = `mutation ($input: ChangeGameRulePlayerSpecInput!) {
	changeGameRulePlayerSpec(input: $input) {
		__typename
		... on ChangeGameRulePlayerSpecSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooSmall { min } } }
	}
}`

const changeGameRuleMatchSpecMutation = `mutation ($input: ChangeGameRuleMatchSpecInput!) {
	changeGameRuleMatchSpec(input: $input) {
		__typename
		... on ChangeGameRuleMatchSpecSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooSmall { min } ... on FieldLessThan { than } ... on FieldGreaterThan { than } } }
	}
}`

func registerGameRule(t *testing.T, token string) map[string]any {
	t.Helper()
	result := client.Data(t, token, registerGameRuleMutation, map[string]any{"input": map[string]any{"name": "Rules " + uuid.NewString()[:8]}}, "registerGameRule")
	require.Equal(t, "RegisterGameRuleSuccess", result["__typename"])
	return result
}

func changeGameRulePlayerSpec(t *testing.T, token string, gameRule map[string]any, maxDecks, maxAvatars int) map[string]any {
	t.Helper()
	input := map[string]any{"id": gameRule["id"], "revision": gameRule["revision"], "maxDecks": maxDecks, "maxAvatars": maxAvatars}
	return client.Data(t, token, changeGameRulePlayerSpecMutation, map[string]any{"input": input}, "changeGameRulePlayerSpec")
}

// 対戦の spec の入力（既定の値。gamerule.DefaultMatchSpec と同じ）に、ID・revision と変えたい項目を足す
func changeGameRuleMatchSpec(t *testing.T, token string, gameRule map[string]any, changes map[string]any) map[string]any {
	t.Helper()
	input := map[string]any{
		"id":                               gameRule["id"],
		"revision":                         gameRule["revision"],
		"totalCardCount":                   40,
		"maxCardDuplicates":                4,
		"minPlayers":                       2,
		"maxPlayers":                       4,
		"maxHandCards":                     6,
		"startingHandCards":                5,
		"rewardCardsByRank":                []int{3, 2, 1, 1},
		"landLevelMultipliers":             []int{1, 2, 4, 8, 16},
		"chainMultipliers":                 []int{100, 150, 200, 250, 300},
		"tollPercentage":                   60,
		"relinquishPercentage":             80,
		"terrainBonusPerLevel":             10,
		"adjacentTerritoryBonus":           10,
		"lapHitPointsRecovery":             10,
		"landElementChangeMultiplier":      2,
		"multiLandElementChangeMultiplier": 1,
	}
	for k, v := range changes {
		input[k] = v
	}
	return client.Data(t, token, changeGameRuleMatchSpecMutation, map[string]any{"input": input}, "changeGameRuleMatchSpec")
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitGameRule(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var gameRule map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		gameRule, err = client.TryData(t.Context(), token, gameRuleQuery, map[string]any{"id": id}, "gameRule")
		if assert.NoError(c, err) {
			assert.Equal(c, "GameRule", gameRule["__typename"])
			assert.Equal(c, revision, gameRule["revision"])
		}
	})
	return gameRule
}

// 起動した後には、既定の名前「デフォルト」のルールが既定の値で 1 つだけあり、read model に投影されている
func TestStartup_RegistersDefaultGameRuleOnceAndProjectsReadModel(t *testing.T) {
	t.Parallel()
	normalizedName := domain.NormalizeName(domain.DefaultName)

	testhelper.Eventually(t, func(c *assert.CollectT) {
		rows, err := models.GameRules(models.GameRuleWhere.NormalizedName.EQ(normalizedName)).All(t.Context(), studioDB)
		if !assert.NoError(c, err) || !assert.Len(c, rows, 1) {
			return
		}
		var metadata readmodel.GameRuleMetadata
		if assert.NoError(c, json.Unmarshal(rows[0].Metadata, &metadata)) {
			assert.Equal(c, domain.DefaultName, metadata.Name)
			assert.Equal(c, gamerule.DefaultMatchSpec().MaxHandCards.Int(), metadata.MatchSpec.MaxHandCards)
		}
	})
}

// 登録は名前だけで、spec は既定の値から始まる
func TestRegisterGameRule_StartsWithTheDefaultSpecs(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	registered := registerGameRule(t, token)

	detail := waitGameRule(t, token, registered["id"], registered["revision"])
	require.Equal(t, map[string]any{"maxDecks": float64(10), "maxAvatars": float64(5)}, detail["playerSpec"])
	matchSpec := detail["matchSpec"].(map[string]any)
	require.Equal(t, float64(40), matchSpec["totalCardCount"])
	require.Equal(t, []any{float64(3), float64(2), float64(1), float64(1)}, matchSpec["rewardCardsByRank"])
}

func TestGameRules_ListsRulesInNameOrder(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	registered := registerGameRule(t, token)
	waitGameRule(t, token, registered["id"], registered["revision"])

	result := client.Data(t, token, gameRulesQuery, map[string]any{"first": 100}, "gameRules")

	require.Equal(t, "GameRuleConnection", result["__typename"])
	names := []string{}
	ids := []any{}
	for _, node := range edgeNodes(result) {
		names = append(names, domain.NormalizeName(node["name"].(string)))
		ids = append(ids, node["id"])
	}
	require.IsNonDecreasing(t, names)
	require.Contains(t, ids, registered["id"])
}

func TestGameRules_ReturnsValidationErrorsForInvalidPaging(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), gameRulesQuery, map[string]any{"first": 0}, "gameRules")

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{map[string]any{"__typename": "FieldOutOfRange", "field": "first"}}, result["errors"])
}

func TestGameRule_ReturnsNotFoundForUnknownID(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), gameRuleQuery, map[string]any{"id": uuid.NewString()}, "gameRule")

	require.Equal(t, "GameRuleNotFoundError", result["__typename"])
}

func TestGameRuleOperations_AreForbiddenForNonOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator-"+testhelper.UniqueID(t)))
	gameRule := map[string]any{"id": uuid.NewString(), "revision": "0"}

	list := client.Data(t, notOperator, gameRulesQuery, nil, "gameRules")
	detail := client.Data(t, notOperator, gameRuleQuery, map[string]any{"id": uuid.NewString()}, "gameRule")
	register := client.Data(t, notOperator, registerGameRuleMutation, map[string]any{"input": map[string]any{"name": "Rules " + uuid.NewString()[:8]}}, "registerGameRule")
	player := changeGameRulePlayerSpec(t, notOperator, gameRule, 3, 2)
	match := changeGameRuleMatchSpec(t, notOperator, gameRule, nil)

	for _, result := range []map[string]any{list, detail, register, player, match} {
		require.Equal(t, "ForbiddenError", result["__typename"])
	}
}

// 名前は比べ方をそろえて一意。起動時に登録した「デフォルト」も同じ名簿に入っている
func TestRegisterGameRule_RejectsNameAlreadyInUse(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), registerGameRuleMutation, map[string]any{"input": map[string]any{"name": domain.DefaultName}}, "registerGameRule")

	require.Equal(t, "GameRuleNameAlreadyInUseError", result["__typename"])
}

func TestRegisterGameRule_ReturnsValidationErrors(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), registerGameRuleMutation, map[string]any{"input": map[string]any{"name": " "}}, "registerGameRule")

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{map[string]any{"__typename": "FieldRequired", "field": "name"}}, result["errors"])
}

func TestChangeGameRuleSpecs_ProjectsTheChangedSpecs(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	registered := registerGameRule(t, token)

	player := changeGameRulePlayerSpec(t, token, registered, 3, 2)
	require.Equal(t, "ChangeGameRulePlayerSpecSuccess", player["__typename"])
	match := changeGameRuleMatchSpec(t, token, player, map[string]any{"tollPercentage": 50, "chainMultipliers": []int{100, 200}})
	require.Equal(t, "ChangeGameRuleMatchSpecSuccess", match["__typename"])

	detail := waitGameRule(t, token, registered["id"], match["revision"])
	require.Equal(t, map[string]any{"maxDecks": float64(3), "maxAvatars": float64(2)}, detail["playerSpec"])
	matchSpec := detail["matchSpec"].(map[string]any)
	require.Equal(t, float64(50), matchSpec["tollPercentage"])
	require.Equal(t, []any{float64(100), float64(200)}, matchSpec["chainMultipliers"])
}

func TestChangeGameRuleSpecs_ReturnValidationErrors(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	registered := registerGameRule(t, token)

	player := changeGameRulePlayerSpec(t, token, registered, 0, 5)
	values := changeGameRuleMatchSpec(t, token, registered, map[string]any{"rewardCardsByRank": []int{}, "chainMultipliers": []int{100, 0}})
	cross := changeGameRuleMatchSpec(t, token, registered, map[string]any{"minPlayers": 3, "maxPlayers": 2, "maxHandCards": 4, "startingHandCards": 5})

	require.Equal(t, []any{map[string]any{"__typename": "FieldTooSmall", "field": "maxDecks", "min": float64(1)}}, player["errors"])
	require.Equal(t, []any{
		map[string]any{"__typename": "FieldRequired", "field": "rewardCardsByRank"},
		map[string]any{"__typename": "FieldTooSmall", "field": "chainMultipliers.1", "min": float64(1)},
	}, values["errors"])
	require.Equal(t, []any{
		map[string]any{"__typename": "FieldLessThan", "field": "maxPlayers", "than": "minPlayers"},
		map[string]any{"__typename": "FieldGreaterThan", "field": "startingHandCards", "than": "maxHandCards"},
	}, cross["errors"])
}

// 同じ spec が見た時点より後に変わっていれば断り、別の spec の変更では断らない
func TestChangeGameRuleSpecs_ConflictOnlyWithinTheSameSpec(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	registered := registerGameRule(t, token)
	require.Equal(t, "ChangeGameRulePlayerSpecSuccess", changeGameRulePlayerSpec(t, token, registered, 3, 2)["__typename"])

	stalePlayer := changeGameRulePlayerSpec(t, token, registered, 4, 2)
	match := changeGameRuleMatchSpec(t, token, registered, map[string]any{"tollPercentage": 50})

	require.Equal(t, "RevisionConflictError", stalePlayer["__typename"])
	require.Equal(t, "ChangeGameRuleMatchSpecSuccess", match["__typename"])
}

func TestChangeGameRuleSpecs_ReturnNotFoundForUnknownID(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	gameRule := map[string]any{"id": uuid.NewString(), "revision": "0"}

	player := changeGameRulePlayerSpec(t, token, gameRule, 3, 2)
	match := changeGameRuleMatchSpec(t, token, gameRule, nil)

	require.Equal(t, "GameRuleNotFoundError", player["__typename"])
	require.Equal(t, "GameRuleNotFoundError", match["__typename"])
}
