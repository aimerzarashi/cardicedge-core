package studio_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const studioRuleQuery = `query ($id: UUID!) {
	studioRule(id: $id) {
		__typename
		... on StudioRule { id name revision boardSpec { minSize maxSize } }
	}
}`

const studioRulesQuery = `query ($first: Int) {
	studioRules(first: $first) {
		__typename
		... on StudioRuleConnection { edges { node { id name } } }
	}
}`

const registerStudioRuleMutation = `mutation ($input: RegisterStudioRuleInput!) {
	registerStudioRule(input: $input) {
		__typename
		... on RegisterStudioRuleSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } } }
	}
}`

const changeStudioRuleBoardSpecMutation = `mutation ($input: ChangeStudioRuleBoardSpecInput!) {
	changeStudioRuleBoardSpec(input: $input) {
		__typename
		... on ChangeStudioRuleBoardSpecSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooSmall { min } ... on FieldLessThan { than } } }
	}
}`

func registerStudioRule(t *testing.T, token string) map[string]any {
	t.Helper()
	result := client.Data(t, token, registerStudioRuleMutation, map[string]any{"input": map[string]any{"name": "Rules " + uuid.NewString()[:8]}}, "registerStudioRule")
	require.Equal(t, "RegisterStudioRuleSuccess", result["__typename"])
	return result
}

func changeStudioRuleBoardSpec(t *testing.T, token string, studioRule map[string]any, minSize, maxSize int) map[string]any {
	t.Helper()
	input := map[string]any{"id": studioRule["id"], "revision": studioRule["revision"], "minSize": minSize, "maxSize": maxSize}
	return client.Data(t, token, changeStudioRuleBoardSpecMutation, map[string]any{"input": input}, "changeStudioRuleBoardSpec")
}

func waitStudioRule(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var studioRule map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		studioRule, err = client.TryData(t.Context(), token, studioRuleQuery, map[string]any{"id": id}, "studioRule")
		if assert.NoError(c, err) {
			assert.Equal(c, "StudioRule", studioRule["__typename"])
			assert.Equal(c, revision, studioRule["revision"])
		}
	})
	return studioRule
}

// 起動した後には、既定の名前「デフォルト」のルールが既定の値で 1 つだけあり、read model に投影されている
func TestStartup_RegistersDefaultStudioRuleOnceAndProjectsReadModel(t *testing.T) {
	t.Parallel()
	normalizedName := domain.NormalizeName(domain.DefaultName)

	testhelper.Eventually(t, func(c *assert.CollectT) {
		rows, err := models.StudioRules(models.StudioRuleWhere.NormalizedName.EQ(normalizedName)).All(t.Context(), studioDB)
		if !assert.NoError(c, err) || !assert.Len(c, rows, 1) {
			return
		}
		var metadata readmodel.StudioRuleMetadata
		if assert.NoError(c, json.Unmarshal(rows[0].Metadata, &metadata)) {
			assert.Equal(c, domain.DefaultName, metadata.Name)
			assert.Equal(c, studiorule.DefaultBoardSpec().Size.MaxSize.Int(), metadata.BoardSpec.MaxSize)
		}
	})
}

// 登録は名前だけで、spec は既定の値から始まり、一覧にも出る
func TestRegisterStudioRule_StartsWithTheDefaultSpecAndIsListed(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	registered := registerStudioRule(t, token)

	detail := waitStudioRule(t, token, registered["id"], registered["revision"])
	require.Equal(t, map[string]any{"minSize": float64(1), "maxSize": float64(32)}, detail["boardSpec"])
	list := client.Data(t, token, studioRulesQuery, map[string]any{"first": 100}, "studioRules")
	ids := []any{}
	for _, node := range edgeNodes(list) {
		ids = append(ids, node["id"])
	}
	require.Contains(t, ids, registered["id"])
}

func TestStudioRuleOperations_AreForbiddenForNonOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator-"+testhelper.UniqueID(t)))

	list := client.Data(t, notOperator, studioRulesQuery, nil, "studioRules")
	detail := client.Data(t, notOperator, studioRuleQuery, map[string]any{"id": uuid.NewString()}, "studioRule")
	register := client.Data(t, notOperator, registerStudioRuleMutation, map[string]any{"input": map[string]any{"name": "Rules " + uuid.NewString()[:8]}}, "registerStudioRule")
	change := changeStudioRuleBoardSpec(t, notOperator, map[string]any{"id": uuid.NewString(), "revision": "0"}, 4, 16)

	for _, result := range []map[string]any{list, detail, register, change} {
		require.Equal(t, "ForbiddenError", result["__typename"])
	}
}

func TestRegisterStudioRule_RejectsNameAlreadyInUse(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), registerStudioRuleMutation, map[string]any{"input": map[string]any{"name": domain.DefaultName}}, "registerStudioRule")

	require.Equal(t, "StudioRuleNameAlreadyInUseError", result["__typename"])
}

func TestRegisterStudioRule_ReturnsValidationErrors(t *testing.T) {
	t.Parallel()

	result := client.Data(t, operators.Token(t), registerStudioRuleMutation, map[string]any{"input": map[string]any{"name": "あいうえおかきくけこさしすせそたちつてとな"}}, "registerStudioRule")

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{map[string]any{"__typename": "FieldTooLong", "field": "name", "max": float64(studiorule.MaxNameLength)}}, result["errors"])
}

func TestChangeStudioRuleBoardSpec_ProjectsTheChangedSpec(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	registered := registerStudioRule(t, token)

	changed := changeStudioRuleBoardSpec(t, token, registered, 4, 16)

	require.Equal(t, "ChangeStudioRuleBoardSpecSuccess", changed["__typename"])
	detail := waitStudioRule(t, token, registered["id"], changed["revision"])
	require.Equal(t, map[string]any{"minSize": float64(4), "maxSize": float64(16)}, detail["boardSpec"])
}

func TestChangeStudioRuleBoardSpec_ReturnsErrors(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	registered := registerStudioRule(t, token)

	belowOne := changeStudioRuleBoardSpec(t, token, registered, 0, 0)
	reversed := changeStudioRuleBoardSpec(t, token, registered, 5, 4)
	unknown := changeStudioRuleBoardSpec(t, token, map[string]any{"id": uuid.NewString(), "revision": "0"}, 4, 16)
	require.Equal(t, "ChangeStudioRuleBoardSpecSuccess", changeStudioRuleBoardSpec(t, token, registered, 4, 16)["__typename"])
	stale := changeStudioRuleBoardSpec(t, token, registered, 2, 16)

	require.Equal(t, []any{
		map[string]any{"__typename": "FieldTooSmall", "field": "minSize", "min": float64(1)},
		map[string]any{"__typename": "FieldTooSmall", "field": "maxSize", "min": float64(1)},
	}, belowOne["errors"])
	require.Equal(t, []any{map[string]any{"__typename": "FieldLessThan", "field": "maxSize", "than": "minSize"}}, reversed["errors"])
	require.Equal(t, "StudioRuleNotFoundError", unknown["__typename"])
	require.Equal(t, "RevisionConflictError", stale["__typename"])
}
