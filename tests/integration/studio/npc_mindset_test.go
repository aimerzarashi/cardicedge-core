package studio_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const npcMindsetFields = `id name availability publication revision registeredAt updatedAt
	actionWeights { action weight }
	criterionWeights { criterion weight }`

const npcMindsetQuery = `query ($id: UUID!) {
	npcMindset(id: $id) {
		__typename
		... on NpcMindset { ` + npcMindsetFields + ` }
	}
}`

const npcMindsetsListQuery = `query ($filter: NpcMindsetFilter, $first: Int, $after: String) {
	npcMindsets(filter: $filter, first: $first, after: $after) {
		__typename
		... on NpcMindsetConnection {
			edges { cursor node { ` + npcMindsetFields + ` } }
			pageInfo { hasNextPage }
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const npcMindsetErrorFields = `... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } ... on FieldOutOfRange { min max } } }`

// 結果の union に ValidationErrors を含まない操作（削除・使用可否の変更）は、含む操作と同じ断片を書けない
func npcMindsetMutation(name, successFields string, withValidationErrors bool) string {
	errorFields := ""
	if withValidationErrors {
		errorFields = npcMindsetErrorFields
	}
	return `mutation ($input: ` + strings.ToUpper(name[:1]) + name[1:] + `Input!) {
	` + name + `(input: $input) {
		__typename
		... on ` + strings.ToUpper(name[:1]) + name[1:] + `Success { ` + successFields + ` }
		` + errorFields + `
	}
}`
}

var (
	registerNpcMindsetMutation            = npcMindsetMutation("registerNpcMindset", "id revision", true)
	renameNpcMindsetMutation              = npcMindsetMutation("renameNpcMindset", "id revision", true)
	setNpcMindsetActionWeightsMutation    = npcMindsetMutation("setNpcMindsetActionWeights", "id revision", true)
	setNpcMindsetCriterionWeightsMutation = npcMindsetMutation("setNpcMindsetCriterionWeights", "id revision", true)
	deleteNpcMindsetMutation              = npcMindsetMutation("deleteNpcMindset", "id", false)
	changeNpcMindsetAvailabilityMutation  = npcMindsetMutation("changeNpcMindsetAvailability", "id revision", false)
)

// 名前が 20 文字までで、UUID（36 文字）をそのまま付けられないため、先頭の 8 文字を使う
func npcMindsetUniqueID(t *testing.T) string {
	t.Helper()
	return testhelper.UniqueID(t)[:8]
}

func npcMindsetOperation(t *testing.T, token, mutation, field string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, mutation, map[string]any{"input": input}, field)
}

func registerNpcMindset(t *testing.T, token, name string) map[string]any {
	t.Helper()
	result := npcMindsetOperation(t, token, registerNpcMindsetMutation, "registerNpcMindset", map[string]any{"name": name})
	require.Equal(t, "RegisterNpcMindsetSuccess", result["__typename"])
	return result
}

func npcMindsetInput(npcMindset map[string]any, extra map[string]any) map[string]any {
	input := map[string]any{"id": npcMindset["id"], "revision": npcMindset["revision"]}
	for k, v := range extra {
		input[k] = v
	}
	return input
}

func renameNpcMindset(t *testing.T, token string, npcMindset map[string]any, name string) map[string]any {
	t.Helper()
	return npcMindsetOperation(t, token, renameNpcMindsetMutation, "renameNpcMindset", npcMindsetInput(npcMindset, map[string]any{"name": name}))
}

func setNpcMindsetActionWeights(t *testing.T, token string, npcMindset map[string]any, weights []any) map[string]any {
	t.Helper()
	return npcMindsetOperation(t, token, setNpcMindsetActionWeightsMutation, "setNpcMindsetActionWeights", npcMindsetInput(npcMindset, map[string]any{"weights": weights}))
}

func setNpcMindsetCriterionWeights(t *testing.T, token string, npcMindset map[string]any, weights []any) map[string]any {
	t.Helper()
	return npcMindsetOperation(t, token, setNpcMindsetCriterionWeightsMutation, "setNpcMindsetCriterionWeights", npcMindsetInput(npcMindset, map[string]any{"weights": weights}))
}

func changeNpcMindsetAvailability(t *testing.T, token string, npcMindset map[string]any, availability string) map[string]any {
	t.Helper()
	return npcMindsetOperation(t, token, changeNpcMindsetAvailabilityMutation, "changeNpcMindsetAvailability", npcMindsetInput(npcMindset, map[string]any{"availability": availability}))
}

func deleteNpcMindset(t *testing.T, token string, npcMindset map[string]any) map[string]any {
	t.Helper()
	return npcMindsetOperation(t, token, deleteNpcMindsetMutation, "deleteNpcMindset", npcMindsetInput(npcMindset, nil))
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitNpcMindset(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var npcMindset map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		npcMindset, err = client.TryData(t.Context(), token, npcMindsetQuery, map[string]any{"id": id}, "npcMindset")
		if assert.NoError(c, err) {
			assert.Equal(c, "NpcMindset", npcMindset["__typename"])
			assert.Equal(c, revision, npcMindset["revision"])
		}
	})
	return npcMindset
}

// 公開した NPC の思考パターン。投影されるまで待つ
func publishedNpcMindset(t *testing.T, token, name string) map[string]any {
	t.Helper()
	published := requirePublished(t, token, "NPC_MINDSET", registerNpcMindset(t, token, name))
	waitNpcMindset(t, token, published["id"], published["revision"])
	return published
}

// 種類・基準のすべてを 1 回ずつ並べた重み（指定した 1 つだけ値を変える）
func actionWeightInputs(action string, weight int) []any {
	actions := []string{
		"DRAW_CARD", "DISCARD_CARD", "USE_SPELL", "ROLL_DICE", "CHOOSE_PATH", "PLACE_CREATURE", "INVADE_TERRITORY", "PAY_TOLL", "LEVEL_UP_LAND",
		"EXCHANGE_CREATURE", "CHANGE_LAND_ELEMENT", "MOVE_CREATURE", "ATTACK_WITH_ITEM", "ATTACK_WITHOUT_ITEM", "DEFEND_WITH_ITEM",
		"DEFEND_WITHOUT_ITEM", "USE_CREATURE_AS_ITEM", "RELINQUISH_TERRITORY", "END_TURN",
	}
	inputs := make([]any, 0, len(actions))
	for _, a := range actions {
		value := 1
		if a == action {
			value = weight
		}
		inputs = append(inputs, map[string]any{"action": a, "weight": value})
	}
	return inputs
}

func criterionWeightInputs(criterion string, weight int) []any {
	criteria := []string{"OWN_TOTAL_MAGIC", "RIVAL_TOTAL_MAGIC", "TERRITORY_COUNT"}
	inputs := make([]any, 0, len(criteria))
	for _, c := range criteria {
		value := 1
		if c == criterion {
			value = weight
		}
		inputs = append(inputs, map[string]any{"criterion": c, "weight": value})
	}
	return inputs
}

func TestRegisterNpcMindset_ListsUnpublishedNpcMindsetWithDefaultWeightsOfOne(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)

	registered := registerNpcMindset(t, token, " バランス-"+id+" ")

	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, npcMindsetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "npcMindsets")
		if assert.NoError(c, err) && assert.Len(c, connection["edges"], 1) {
			assert.Equal(c, registered["revision"], edgeNodes(connection)[0]["revision"])
		}
	})
	node := edgeNodes(connection)[0]
	require.Equal(t, registered["id"], node["id"])
	require.Equal(t, "バランス-"+id, node["name"])
	require.Equal(t, "AVAILABLE", node["availability"])
	require.Equal(t, "UNPUBLISHED", node["publication"])
	require.Equal(t, node["registeredAt"], node["updatedAt"])
	require.Len(t, node["actionWeights"], 19)
	for _, weight := range node["actionWeights"].([]any) {
		require.EqualValues(t, 1, weight.(map[string]any)["weight"])
	}
	// 採点基準は定義の順（自分の総魔力・相手の総魔力・領地の数）
	require.Equal(t, []any{
		map[string]any{"criterion": "OWN_TOTAL_MAGIC", "weight": float64(1)}, map[string]any{"criterion": "RIVAL_TOTAL_MAGIC", "weight": float64(1)},
		map[string]any{"criterion": "TERRITORY_COUNT", "weight": float64(1)},
	}, node["criterionWeights"])
	detail := waitNpcMindset(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestRegisterNpcMindset_ReturnsFieldErrorForTooLongName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	result := npcMindsetOperation(t, token, registerNpcMindsetMutation, "registerNpcMindset", map[string]any{"name": strings.Repeat("あ", 21)})

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{map[string]any{"__typename": "FieldTooLong", "field": "name", "max": float64(20)}}, result["errors"])
}

func TestNpcMindsets_FiltersByPublicationAndAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	registered := registerNpcMindset(t, token, "名前-"+id)
	waitNpcMindset(t, token, registered["id"], registered["revision"])

	unpublished := client.Data(t, token, npcMindsetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"UNPUBLISHED"}, "availabilities": []any{"AVAILABLE"}}}, "npcMindsets")
	published := client.Data(t, token, npcMindsetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"PUBLISHED", "CHANGED"}}}, "npcMindsets")
	unavailable := client.Data(t, token, npcMindsetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "availabilities": []any{"UNAVAILABLE"}}}, "npcMindsets")
	empty := client.Data(t, token, npcMindsetsListQuery, map[string]any{"filter": map[string]any{"availabilities": []any{}, "publications": []any{}}}, "npcMindsets")

	require.Len(t, unpublished["edges"], 1)
	require.Empty(t, published["edges"])
	require.Empty(t, unavailable["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.availabilities"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.publications"},
	}}, empty)
}

func TestRenameNpcMindset_ShowsNewNameAndFreesOldName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	npcMindset := registerNpcMindset(t, token, "バランス-"+id)

	renamed := renameNpcMindset(t, token, npcMindset, "侵略型-"+id)

	require.Equal(t, "RenameNpcMindsetSuccess", renamed["__typename"])
	require.NotEqual(t, npcMindset["revision"], renamed["revision"])
	require.Equal(t, "侵略型-"+id, waitNpcMindset(t, token, npcMindset["id"], renamed["revision"])["name"])
	registerNpcMindset(t, token, "バランス-"+id)
}

// 同じ重みでは変わらず、revision も進まない
func TestSetNpcMindsetWeights_ShowsReplacedWeightsAndSameWeightsKeepRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	npcMindset := registerNpcMindset(t, token, "侵略型-"+npcMindsetUniqueID(t))

	actions := setNpcMindsetActionWeights(t, token, npcMindset, actionWeightInputs("INVADE_TERRITORY", 100))
	sameActions := setNpcMindsetActionWeights(t, token, ref(actions), actionWeightInputs("INVADE_TERRITORY", 100))
	criteria := setNpcMindsetCriterionWeights(t, token, ref(actions), criterionWeightInputs("RIVAL_TOTAL_MAGIC", 3))

	require.Equal(t, "SetNpcMindsetActionWeightsSuccess", actions["__typename"])
	require.Equal(t, actions, sameActions)
	require.Equal(t, "SetNpcMindsetCriterionWeightsSuccess", criteria["__typename"])
	detail := waitNpcMindset(t, token, npcMindset["id"], criteria["revision"])
	require.Contains(t, detail["actionWeights"], map[string]any{"action": "INVADE_TERRITORY", "weight": float64(100)})
	require.Contains(t, detail["actionWeights"], map[string]any{"action": "PAY_TOLL", "weight": float64(1)})
	require.Contains(t, detail["criterionWeights"], map[string]any{"criterion": "RIVAL_TOTAL_MAGIC", "weight": float64(3)})
}

func TestSetNpcMindsetWeights_ReturnsFieldErrors(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	npcMindset := registerNpcMindset(t, token, "バランス-"+npcMindsetUniqueID(t))
	missing := actionWeightInputs("", 1)[1:]
	duplicated := append(actionWeightInputs("", 1), map[string]any{"action": "END_TURN", "weight": 1})

	outOfRange := setNpcMindsetActionWeights(t, token, npcMindset, actionWeightInputs("DRAW_CARD", 101))
	missingResult := setNpcMindsetActionWeights(t, token, npcMindset, missing)
	duplicatedResult := setNpcMindsetActionWeights(t, token, npcMindset, duplicated)
	criterionOutOfRange := setNpcMindsetCriterionWeights(t, token, npcMindset, criterionWeightInputs("TERRITORY_COUNT", -1))
	criterionMissing := setNpcMindsetCriterionWeights(t, token, npcMindset, criterionWeightInputs("", 1)[1:])

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldOutOfRange", "field": "weights.0.weight", "min": float64(0), "max": float64(100)},
	}}, outOfRange)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "weights"},
	}}, missingResult)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldDuplicated", "field": "weights.19"},
	}}, duplicatedResult)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldOutOfRange", "field": "weights.2.weight", "min": float64(0), "max": float64(100)},
	}}, criterionOutOfRange)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "weights"},
	}}, criterionMissing)
}

// 公開は中身が同じでも何度でもでき、使用可否の同じ値への変更は revision を進めない
func TestPublishNpcMindset_CanBeRepeatedAndShowsChangedUntilRepublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedNpcMindset(t, token, "公開-"+npcMindsetUniqueID(t))

	again := requirePublished(t, token, "NPC_MINDSET", published)
	againDetail := waitNpcMindset(t, token, published["id"], again["revision"])
	unavailable := changeNpcMindsetAvailability(t, token, again, "UNAVAILABLE")
	same := changeNpcMindsetAvailability(t, token, ref(unavailable), "UNAVAILABLE")
	unavailableDetail := waitNpcMindset(t, token, published["id"], unavailable["revision"])
	republished := requirePublished(t, token, "NPC_MINDSET", unavailable)
	republishedDetail := waitNpcMindset(t, token, published["id"], republished["revision"])

	require.NotEqual(t, published["revision"], again["revision"])
	require.Equal(t, "PUBLISHED", againDetail["publication"])
	require.Equal(t, "ChangeNpcMindsetAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, unavailable, same)
	require.Equal(t, "UNAVAILABLE", unavailableDetail["availability"])
	require.Equal(t, "CHANGED", unavailableDetail["publication"])
	require.Equal(t, "UNAVAILABLE", republishedDetail["availability"])
	require.Equal(t, "PUBLISHED", republishedDetail["publication"])
}

// 名前は公開・使用可否によらず、すべての思考パターンの中で一意
func TestNpcMindsetName_IsUniqueAmongAllNpcMindsetsRegardlessOfStates(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	published := publishedNpcMindset(t, token, "公開-"+id)
	unpublished := registerNpcMindset(t, token, "未公開-"+id)

	sameAsPublished := npcMindsetOperation(t, token, registerNpcMindsetMutation, "registerNpcMindset", map[string]any{"name": " 公開-" + id})
	renameToPublished := renameNpcMindset(t, token, unpublished, "公開-"+id)
	unavailable := changeNpcMindsetAvailability(t, token, published, "UNAVAILABLE")
	sameAsUnavailable := npcMindsetOperation(t, token, registerNpcMindsetMutation, "registerNpcMindset", map[string]any{"name": "公開-" + id})

	require.Equal(t, "NpcMindsetNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "NpcMindsetNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "ChangeNpcMindsetAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, "NpcMindsetNameAlreadyInUseError", sameAsUnavailable["__typename"])
}

// 名前と重みは公開した後も使用不可でも変えられ、公開したものは変更ありになる
func TestNpcMindsetEditing_IsAllowedWhenPublishedOrUnavailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	published := publishedNpcMindset(t, token, "公開-"+id)
	unavailable := ref(changeNpcMindsetAvailability(t, token, registerNpcMindset(t, token, "使用不可-"+id), "UNAVAILABLE"))
	tests := []struct {
		name       string
		npcMindset map[string]any
		want       string
	}{
		{name: "published", npcMindset: published, want: "CHANGED"},
		{name: "unavailable", npcMindset: unavailable, want: "UNPUBLISHED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renameNpcMindset(t, token, tt.npcMindset, "別名-"+tt.name[:3]+"-"+id)
			require.Equal(t, "RenameNpcMindsetSuccess", renamed["__typename"])
			actions := setNpcMindsetActionWeights(t, token, ref(renamed), actionWeightInputs("PAY_TOLL", 50))
			require.Equal(t, "SetNpcMindsetActionWeightsSuccess", actions["__typename"])

			criteria := setNpcMindsetCriterionWeights(t, token, ref(actions), criterionWeightInputs("OWN_TOTAL_MAGIC", 7))

			require.Equal(t, "SetNpcMindsetCriterionWeightsSuccess", criteria["__typename"])
			detail := waitNpcMindset(t, token, tt.npcMindset["id"], criteria["revision"])
			require.Equal(t, "別名-"+tt.name[:3]+"-"+id, detail["name"])
			require.Equal(t, tt.want, detail["publication"])
			require.Contains(t, detail["actionWeights"], map[string]any{"action": "PAY_TOLL", "weight": float64(50)})
			require.Contains(t, detail["criterionWeights"], map[string]any{"criterion": "OWN_TOTAL_MAGIC", "weight": float64(7)})
		})
	}
}

// 公開したことがあるものは、使用不可にしても消せない（NPC のアバターから使われうるため）
func TestDeleteNpcMindset_IsRejectedOncePublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedNpcMindset(t, token, "公開-"+npcMindsetUniqueID(t))

	whenPublished := deleteNpcMindset(t, token, published)
	unavailable := changeNpcMindsetAvailability(t, token, published, "UNAVAILABLE")
	whenUnavailable := deleteNpcMindset(t, token, ref(unavailable))

	require.Equal(t, "NpcMindsetAlreadyPublishedError", whenPublished["__typename"])
	require.Equal(t, "NpcMindsetAlreadyPublishedError", whenUnavailable["__typename"])
}

// 比べるのは操作の revision のタグだけ。変更は、同じものを変える操作と、すべてを読む削除の revision を古くする
func TestNpcMindsetMutations_ReturnRevisionConflictWhenNpcMindsetChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	nameChanged := registerNpcMindset(t, token, "名前-"+id)
	require.Equal(t, "RenameNpcMindsetSuccess", renameNpcMindset(t, token, nameChanged, "名前2-"+id)["__typename"])
	actionsChanged := registerNpcMindset(t, token, "行動-"+id)
	require.Equal(t, "SetNpcMindsetActionWeightsSuccess", setNpcMindsetActionWeights(t, token, actionsChanged, actionWeightInputs("PAY_TOLL", 50))["__typename"])
	criteriaChanged := registerNpcMindset(t, token, "基準-"+id)
	require.Equal(t, "SetNpcMindsetCriterionWeightsSuccess", setNpcMindsetCriterionWeights(t, token, criteriaChanged, criterionWeightInputs("OWN_TOTAL_MAGIC", 7))["__typename"])
	availabilityChanged := registerNpcMindset(t, token, "使用可否-"+id)
	require.Equal(t, "ChangeNpcMindsetAvailabilitySuccess", changeNpcMindsetAvailability(t, token, availabilityChanged, "UNAVAILABLE")["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "rename_after_name", stale: nameChanged, mutation: renameNpcMindsetMutation, field: "renameNpcMindset", extra: map[string]any{"name": "名前3-" + id}},
		{name: "delete_after_name", stale: nameChanged, mutation: deleteNpcMindsetMutation, field: "deleteNpcMindset"},
		{name: "set_action_weights_after_action_weights", stale: actionsChanged, mutation: setNpcMindsetActionWeightsMutation, field: "setNpcMindsetActionWeights",
			extra: map[string]any{"weights": actionWeightInputs("PAY_TOLL", 60)}},
		{name: "delete_after_action_weights", stale: actionsChanged, mutation: deleteNpcMindsetMutation, field: "deleteNpcMindset"},
		{name: "set_criterion_weights_after_criterion_weights", stale: criteriaChanged, mutation: setNpcMindsetCriterionWeightsMutation, field: "setNpcMindsetCriterionWeights",
			extra: map[string]any{"weights": criterionWeightInputs("OWN_TOTAL_MAGIC", 8)}},
		{name: "delete_after_criterion_weights", stale: criteriaChanged, mutation: deleteNpcMindsetMutation, field: "deleteNpcMindset"},
		{name: "change_availability_after_availability", stale: availabilityChanged, mutation: changeNpcMindsetAvailabilityMutation, field: "changeNpcMindsetAvailability", extra: map[string]any{"availability": "AVAILABLE"}},
		{name: "delete_after_availability", stale: availabilityChanged, mutation: deleteNpcMindsetMutation, field: "deleteNpcMindset"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := npcMindsetOperation(t, token, tt.mutation, tt.field, npcMindsetInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前・行動の重み・採点基準の重み・使用可否は別の境界なので、互いの変更で revision を古くしない。公開は今の姿をまるごと出すので、どれかが変わっていれば断る
func TestNpcMindsetMutations_DifferentBoundariesDoNotConflictExceptPublish(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	npcMindset := registerNpcMindset(t, token, "バランス-"+id)

	renamed := renameNpcMindset(t, token, npcMindset, "侵略型-"+id)
	actions := setNpcMindsetActionWeights(t, token, npcMindset, actionWeightInputs("PAY_TOLL", 50))
	criteria := setNpcMindsetCriterionWeights(t, token, npcMindset, criterionWeightInputs("OWN_TOTAL_MAGIC", 7))
	availability := changeNpcMindsetAvailability(t, token, npcMindset, "UNAVAILABLE")
	stale := publishMaster(t, token, "NPC_MINDSET", npcMindset)

	require.Equal(t, "RenameNpcMindsetSuccess", renamed["__typename"])
	require.Equal(t, "SetNpcMindsetActionWeightsSuccess", actions["__typename"])
	require.Equal(t, "SetNpcMindsetCriterionWeightsSuccess", criteria["__typename"])
	require.Equal(t, "ChangeNpcMindsetAvailabilitySuccess", availability["__typename"])
	require.Equal(t, "RevisionConflictError", stale["__typename"])
}

func TestDeleteNpcMindset_RemovesUnpublishedNpcMindsetAndFreesName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	name := "バランス-" + npcMindsetUniqueID(t)
	npcMindset := registerNpcMindset(t, token, name)
	waitNpcMindset(t, token, npcMindset["id"], npcMindset["revision"])

	deleted := deleteNpcMindset(t, token, npcMindset)

	require.Equal(t, map[string]any{"__typename": "DeleteNpcMindsetSuccess", "id": npcMindset["id"]}, deleted)
	registerNpcMindset(t, token, name)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		found, err := client.TryData(t.Context(), token, npcMindsetQuery, map[string]any{"id": npcMindset["id"]}, "npcMindset")
		if assert.NoError(c, err) {
			assert.Equal(c, "NpcMindsetNotFoundError", found["__typename"])
		}
	})
}

func TestNpcMindsetOperations_ReturnResultTypeWhenNotFoundOrNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}
	actionWeights := map[string]any{"weights": actionWeightInputs("", 1)}
	criterionWeights := map[string]any{"weights": criterionWeightInputs("", 1)}
	tests := []struct {
		name      string
		token     string
		operation string
		field     string
		variables map[string]any
		want      string
	}{
		{name: "detail_of_unknown", token: operators.Token(t), operation: npcMindsetQuery, field: "npcMindset",
			variables: map[string]any{"id": uuid.NewString()}, want: "NpcMindsetNotFoundError"},
		{name: "rename_unknown", token: operators.Token(t), operation: renameNpcMindsetMutation, field: "renameNpcMindset",
			variables: map[string]any{"input": npcMindsetInput(unknown, map[string]any{"name": "バランス-" + npcMindsetUniqueID(t)})}, want: "NpcMindsetNotFoundError"},
		{name: "set_action_weights_unknown", token: operators.Token(t), operation: setNpcMindsetActionWeightsMutation, field: "setNpcMindsetActionWeights",
			variables: map[string]any{"input": npcMindsetInput(unknown, actionWeights)}, want: "NpcMindsetNotFoundError"},
		{name: "set_criterion_weights_unknown", token: operators.Token(t), operation: setNpcMindsetCriterionWeightsMutation, field: "setNpcMindsetCriterionWeights",
			variables: map[string]any{"input": npcMindsetInput(unknown, criterionWeights)}, want: "NpcMindsetNotFoundError"},
		{name: "delete_unknown", token: operators.Token(t), operation: deleteNpcMindsetMutation, field: "deleteNpcMindset",
			variables: map[string]any{"input": unknown}, want: "NpcMindsetNotFoundError"},
		{name: "change_availability_unknown", token: operators.Token(t), operation: changeNpcMindsetAvailabilityMutation, field: "changeNpcMindsetAvailability",
			variables: map[string]any{"input": npcMindsetInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "NpcMindsetNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: npcMindsetsListQuery, field: "npcMindsets",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "detail_by_not_operator", token: notOperator, operation: npcMindsetQuery, field: "npcMindset",
			variables: map[string]any{"id": uuid.NewString()}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerNpcMindsetMutation, field: "registerNpcMindset",
			variables: map[string]any{"input": map[string]any{"name": "バランス-" + npcMindsetUniqueID(t)}}, want: "ForbiddenError"},
		{name: "rename_by_not_operator", token: notOperator, operation: renameNpcMindsetMutation, field: "renameNpcMindset",
			variables: map[string]any{"input": npcMindsetInput(unknown, map[string]any{"name": "バランス"})}, want: "ForbiddenError"},
		{name: "set_action_weights_by_not_operator", token: notOperator, operation: setNpcMindsetActionWeightsMutation, field: "setNpcMindsetActionWeights",
			variables: map[string]any{"input": npcMindsetInput(unknown, actionWeights)}, want: "ForbiddenError"},
		{name: "set_criterion_weights_by_not_operator", token: notOperator, operation: setNpcMindsetCriterionWeightsMutation, field: "setNpcMindsetCriterionWeights",
			variables: map[string]any{"input": npcMindsetInput(unknown, criterionWeights)}, want: "ForbiddenError"},
		{name: "delete_by_not_operator", token: notOperator, operation: deleteNpcMindsetMutation, field: "deleteNpcMindset",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "change_availability_by_not_operator", token: notOperator, operation: changeNpcMindsetAvailabilityMutation, field: "changeNpcMindsetAvailability",
			variables: map[string]any{"input": npcMindsetInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "ForbiddenError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := client.Post(t, tt.token, tt.operation, tt.variables)

			require.Equal(t, http.StatusOK, status)
			require.Nil(t, body["errors"])
			require.Equal(t, tt.want, body["data"].(map[string]any)[tt.field].(map[string]any)["__typename"])
		})
	}
}

// 削除した思考パターンへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す
func TestNpcMindsetMutations_ReturnDeletedErrorAfterDeletion(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	npcMindset := registerNpcMindset(t, token, "慎重-"+id)
	require.Equal(t, "DeleteNpcMindsetSuccess", deleteNpcMindset(t, token, npcMindset)["__typename"])

	renamed := renameNpcMindset(t, token, npcMindset, "大胆-"+id)
	published := publishMaster(t, token, "NPC_MINDSET", npcMindset)

	require.Equal(t, "NpcMindsetDeletedError", renamed["__typename"])
	require.Equal(t, "MasterNotFoundError", published["__typename"])
}
