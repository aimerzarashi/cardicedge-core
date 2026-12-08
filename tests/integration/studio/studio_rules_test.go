package studio_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const studioRulesQuery = `query {
	studioRules {
		__typename
		... on StudioRules { board { minSize maxSize } }
	}
}`

const registerStudioRulesMutation = `mutation ($input: RegisterStudioRulesInput!) {
	registerStudioRules(input: $input) {
		__typename
		... on RegisterStudioRulesSuccess { id }
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } ... on FieldTooSmall { min } ... on FieldLessThan { than } } }
	}
}`

// 起動した後には、既定の名前「デフォルト」のルールが既定の値で 1 つだけあり、read model に投影されている
func TestStartup_RegistersDefaultStudioRulesOnceAndProjectsReadModel(t *testing.T) {
	t.Parallel()
	normalizedName := domain.NormalizeName(studiorules.DefaultName)

	testhelper.Eventually(t, func(c *assert.CollectT) {
		rows, err := models.StudioRules(models.StudioRuleWhere.NormalizedName.EQ(normalizedName)).All(t.Context(), studioDB)
		if !assert.NoError(c, err) || !assert.Len(c, rows, 1) {
			return
		}
		var metadata readmodel.StudioRulesMetadata
		if assert.NoError(c, json.Unmarshal(rows[0].Metadata, &metadata)) {
			assert.Equal(c, studiorules.DefaultName, metadata.Name)
			assert.Equal(c, studiorules.Defaults().Board.MaxSize.Int(), metadata.Rules.Board.MaxSize)
		}
	})
}

func TestStudioRules_ReturnsDefaultBoardRangeToOperator(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	var rules map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		rules, err = client.TryData(t.Context(), token, studioRulesQuery, nil, "studioRules")
		if assert.NoError(c, err) {
			assert.Equal(c, "StudioRules", rules["__typename"])
		}
	})

	defaults := studiorules.Defaults().Board
	require.Equal(t, map[string]any{
		"__typename": "StudioRules",
		"board":      map[string]any{"minSize": float64(defaults.MinSize), "maxSize": float64(defaults.MaxSize)},
	}, rules)
}

func TestStudioRules_IsForbiddenForNonOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator-"+testhelper.UniqueID(t)))

	status, body := client.Post(t, notOperator, studioRulesQuery, nil)

	require.Equal(t, http.StatusOK, status)
	require.Nil(t, body["errors"])
	require.Equal(t, "ForbiddenError", body["data"].(map[string]any)["studioRules"].(map[string]any)["__typename"])
}

func TestRegisterStudioRules_ProjectsRegisteredRules(t *testing.T) {
	t.Parallel()
	name := "Rules " + testhelper.UniqueID(t)[:8]

	result := client.Data(t, operators.Token(t), registerStudioRulesMutation, map[string]any{"input": studioRulesInput(name, 4, 16)}, "registerStudioRules")

	require.Equal(t, "RegisterStudioRulesSuccess", result["__typename"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		row, err := models.FindStudioRule(t.Context(), studioDB, result["id"].(string))
		if !assert.NoError(c, err) {
			return
		}
		var metadata readmodel.StudioRulesMetadata
		if assert.NoError(c, json.Unmarshal(row.Metadata, &metadata)) {
			assert.Equal(c, domain.NormalizeName(name), row.NormalizedName)
			assert.Equal(c, name, metadata.Name)
			assert.Equal(c, readmodel.StudioRulesBoardMetadata{MinSize: 4, MaxSize: 16}, metadata.Rules.Board)
		}
	})
}

func TestRegisterStudioRules_RejectsNameAlreadyInUse(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), registerStudioRulesMutation, map[string]any{"input": studioRulesInput(studiorules.DefaultName, 1, 32)}, "registerStudioRules")

	require.Equal(t, "StudioRulesNameAlreadyInUseError", result["__typename"])
}

func TestRegisterStudioRules_ReturnsValidationErrors(t *testing.T) {
	tests := []struct {
		name  string
		input map[string]any
		want  []any
	}{
		{
			name:  "too_long_name_and_sizes_below_one",
			input: studioRulesInput("あいうえおかきくけこさしすせそたちつてとな", 0, 0),
			want: []any{
				map[string]any{"__typename": "FieldTooLong", "field": "name", "max": float64(studiorules.MaxNameLength)},
				map[string]any{"__typename": "FieldTooSmall", "field": "board.minSize", "min": float64(1)},
				map[string]any{"__typename": "FieldTooSmall", "field": "board.maxSize", "min": float64(1)},
			},
		},
		{
			name:  "max_size_below_min_size",
			input: studioRulesInput("ok", 5, 4),
			want: []any{
				map[string]any{"__typename": "FieldLessThan", "field": "board.maxSize", "than": "board.minSize"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := client.Data(t, operators.Token(t), registerStudioRulesMutation, map[string]any{"input": tt.input}, "registerStudioRules")

			require.Equal(t, "ValidationErrors", result["__typename"])
			require.Equal(t, tt.want, result["errors"])
		})
	}
}

func TestRegisterStudioRules_IsForbiddenForNonOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator-"+testhelper.UniqueID(t)))

	result := client.Data(t, notOperator, registerStudioRulesMutation, map[string]any{"input": studioRulesInput("Rules "+testhelper.UniqueID(t)[:8], 1, 32)}, "registerStudioRules")

	require.Equal(t, "ForbiddenError", result["__typename"])
}

func studioRulesInput(name string, minSize, maxSize int) map[string]any {
	return map[string]any{"name": name, "board": map[string]any{"minSize": minSize, "maxSize": maxSize}}
}
