package studio_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const gameRulesQuery = `query {
	gameRules {
		__typename
		... on GameRules { match { minPlayers maxPlayers maxHandCards startingHandCards } }
	}
}`

const registerGameRulesMutation = `mutation ($input: RegisterGameRulesInput!) {
	registerGameRules(input: $input) {
		__typename
		... on RegisterGameRulesSuccess { id }
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } ... on FieldTooSmall { min } ... on FieldLessThan { than } ... on FieldGreaterThan { than } } }
	}
}`

// 起動した後には、既定の名前「デフォルト」のルールが既定の値で 1 つだけあり、read model に投影されている
func TestStartup_RegistersDefaultGameRulesOnceAndProjectsReadModel(t *testing.T) {
	t.Parallel()
	normalizedName := domain.NormalizeName(gamerules.DefaultName)

	testhelper.Eventually(t, func(c *assert.CollectT) {
		rows, err := models.GameRules(models.GameRuleWhere.NormalizedName.EQ(normalizedName)).All(t.Context(), studioDB)
		if !assert.NoError(c, err) || !assert.Len(c, rows, 1) {
			return
		}
		var metadata readmodel.GameRulesMetadata
		if assert.NoError(c, json.Unmarshal(rows[0].Metadata, &metadata)) {
			assert.Equal(c, gamerules.DefaultName, metadata.Name)
			assert.Equal(c, gamerules.Defaults().Match.MaxHandCards.Int(), metadata.Rules.Match.MaxHandCards)
		}
	})
}

func TestGameRules_ReturnsDefaultMatchRulesToOperator(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	var rules map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		rules, err = client.TryData(t.Context(), token, gameRulesQuery, nil, "gameRules")
		if assert.NoError(c, err) {
			assert.Equal(c, "GameRules", rules["__typename"])
		}
	})

	defaults := gamerules.Defaults().Match
	require.Equal(t, map[string]any{
		"__typename": "GameRules",
		"match": map[string]any{
			"minPlayers":        float64(defaults.MinPlayers),
			"maxPlayers":        float64(defaults.MaxPlayers),
			"maxHandCards":      float64(defaults.MaxHandCards),
			"startingHandCards": float64(defaults.StartingHandCards),
		},
	}, rules)
}

func TestGameRules_IsForbiddenForNonOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator-"+testhelper.UniqueID(t)))

	status, body := client.Post(t, notOperator, gameRulesQuery, nil)

	require.Equal(t, http.StatusOK, status)
	require.Nil(t, body["errors"])
	require.Equal(t, "ForbiddenError", body["data"].(map[string]any)["gameRules"].(map[string]any)["__typename"])
}

func TestRegisterGameRules_ProjectsRegisteredRules(t *testing.T) {
	t.Parallel()
	name := "Rules " + testhelper.UniqueID(t)[:8]
	input := gameRulesInput(name)
	input["player"].(map[string]any)["maxDecks"] = 7

	result := client.Data(t, operators.Token(t), registerGameRulesMutation, map[string]any{"input": input}, "registerGameRules")

	require.Equal(t, "RegisterGameRulesSuccess", result["__typename"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		row, err := models.FindGameRule(t.Context(), studioDB, result["id"].(string))
		if !assert.NoError(c, err) {
			return
		}
		var metadata readmodel.GameRulesMetadata
		if assert.NoError(c, json.Unmarshal(row.Metadata, &metadata)) {
			assert.Equal(c, domain.NormalizeName(name), row.NormalizedName)
			assert.Equal(c, name, metadata.Name)
			assert.Equal(c, 7, metadata.Rules.Player.MaxDecks)
		}
	})
}

// 名前は比べ方をそろえて一意。起動時に登録した「デフォルト」も同じ名簿に入っている
func TestRegisterGameRules_RejectsNameAlreadyInUse(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), registerGameRulesMutation, map[string]any{"input": gameRulesInput(gamerules.DefaultName)}, "registerGameRules")

	require.Equal(t, "GameRulesNameAlreadyInUseError", result["__typename"])
}

func TestRegisterGameRules_ReturnsValidationErrors(t *testing.T) {
	t.Parallel()
	input := gameRulesInput("")
	input["player"].(map[string]any)["maxDecks"] = 0
	input["match"].(map[string]any)["chainMultipliers"] = []int{100, 0}
	input["match"].(map[string]any)["rewardCardsByRank"] = []int{}

	result := client.Data(t, operators.Token(t), registerGameRulesMutation, map[string]any{"input": input}, "registerGameRules")

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{
		map[string]any{"__typename": "FieldRequired", "field": "name"},
		map[string]any{"__typename": "FieldTooSmall", "field": "player.maxDecks", "min": float64(1)},
		map[string]any{"__typename": "FieldRequired", "field": "match.rewardCardsByRank"},
		map[string]any{"__typename": "FieldTooSmall", "field": "match.chainMultipliers.1", "min": float64(1)},
	}, result["errors"])
}

func TestRegisterGameRules_ReturnsCrossFieldValidationErrors(t *testing.T) {
	t.Parallel()
	input := gameRulesInput("Rules " + testhelper.UniqueID(t)[:8])
	match := input["match"].(map[string]any)
	match["minPlayers"] = 3
	match["maxPlayers"] = 2
	match["maxHandCards"] = 4
	match["startingHandCards"] = 5

	result := client.Data(t, operators.Token(t), registerGameRulesMutation, map[string]any{"input": input}, "registerGameRules")

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{
		map[string]any{"__typename": "FieldLessThan", "field": "match.maxPlayers", "than": "match.minPlayers"},
		map[string]any{"__typename": "FieldGreaterThan", "field": "match.startingHandCards", "than": "match.maxHandCards"},
	}, result["errors"])
}

func TestRegisterGameRules_IsForbiddenForNonOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator-"+testhelper.UniqueID(t)))

	result := client.Data(t, notOperator, registerGameRulesMutation, map[string]any{"input": gameRulesInput("Rules " + testhelper.UniqueID(t)[:8])}, "registerGameRules")

	require.Equal(t, "ForbiddenError", result["__typename"])
}

// 既定の値（gamerules.Defaults と同じ）の入力。テストは変えたい項目だけを書き換える
func gameRulesInput(name string) map[string]any {
	return map[string]any{
		"name":   name,
		"player": map[string]any{"maxDecks": 10, "maxAvatars": 5},
		"deck":   map[string]any{"totalCardCount": 40, "maxCardDuplicates": 4},
		"match": map[string]any{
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
		},
	}
}
