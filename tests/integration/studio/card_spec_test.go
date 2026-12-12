package studio_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const changeCardRarityMutation = `mutation ($input: ChangeCardRarityInput!) {
	changeCardRarity(input: $input) {
		__typename
		... on ChangeCardRaritySuccess { id revision }
	}
}`

func changeCardRarity(t *testing.T, token string, id, revision any, rarity string) map[string]any {
	t.Helper()
	return client.Data(t, token, changeCardRarityMutation, map[string]any{"input": map[string]any{"id": id, "revision": revision, "rarity": rarity}}, "changeCardRarity")
}

func TestChangeCardCostAndRarity_ChangesCardOfAnyKind(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerEachKind(t, token, id)

	revisions := map[any]any{}
	for _, card := range registered {
		costChanged := changeCardCost(t, token, card["id"], card["revision"], 30)
		require.Equal(t, "ChangeCardCostSuccess", costChanged["__typename"])
		require.Equal(t, card["id"], costChanged["id"])
		require.NotEqual(t, card["revision"], costChanged["revision"])
		rarityChanged := changeCardRarity(t, token, card["id"], costChanged["revision"], "RARE")
		require.Equal(t, "ChangeCardRaritySuccess", rarityChanged["__typename"])
		require.Equal(t, card["id"], rarityChanged["id"])
		require.NotEqual(t, costChanged["revision"], rarityChanged["revision"])
		revisions[card["id"]] = rarityChanged["revision"]
	}

	testhelper.Eventually(t, func(c *assert.CollectT) {
		connection, err := client.TryData(t.Context(), token, cardsQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "cards")
		if !assert.NoError(c, err) {
			return
		}
		edges := connection["edges"].([]any)
		assert.Len(c, edges, 3)
		for _, edge := range edges {
			node := edge.(map[string]any)["node"].(map[string]any)
			assert.Equal(c, float64(30), node["cost"])
			assert.Equal(c, "RARE", node["rarity"])
			assert.Equal(c, revisions[node["id"]], node["revision"])
		}
	})
}

// 同じ値への変更は成功し、revision を進めない
func TestChangeCardCostAndRarity_KeepRevisionWhenUnchanged(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	costChanged := changeCardCost(t, token, card["id"], card["revision"], 10)
	rarityChanged := changeCardRarity(t, token, card["id"], card["revision"], "NORMAL")

	require.Equal(t, card["revision"], costChanged["revision"])
	require.Equal(t, card["revision"], rarityChanged["revision"])
}

func TestChangeCardCostAndRarity_ReturnResultTypePerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	notCardID := registerNonCardID(t, token)
	// 性能の操作が読むのは性能の境界なので、古くするのも性能の変更（公開では古くならない）
	stale := registerItem(t, token, "ポーション-"+id)["item"].(map[string]any)
	require.Equal(t, "ChangeCardCostSuccess", changeCardCost(t, token, stale["id"], stale["revision"], 20)["__typename"])
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	tests := []struct {
		name     string
		mutation string
		field    string
		token    string
		input    map[string]any
		want     string
	}{
		{name: "cost_unknown_card", mutation: changeCardCostMutation, field: "changeCardCost", token: token, input: map[string]any{"id": uuid.NewString(), "revision": "1", "cost": 30}, want: "CardNotFoundError"},
		{name: "cost_not_a_card", mutation: changeCardCostMutation, field: "changeCardCost", token: token, input: map[string]any{"id": notCardID, "revision": "1", "cost": 30}, want: "CardNotFoundError"},
		{name: "cost_stale_revision", mutation: changeCardCostMutation, field: "changeCardCost", token: token, input: map[string]any{"id": stale["id"], "revision": stale["revision"], "cost": 30}, want: "RevisionConflictError"},
		{name: "cost_negative", mutation: changeCardCostMutation, field: "changeCardCost", token: token, input: map[string]any{"id": card["id"], "revision": card["revision"], "cost": -1}, want: "ValidationErrors"},
		{name: "cost_not_operator", mutation: changeCardCostMutation, field: "changeCardCost", token: notOperator, input: map[string]any{"id": card["id"], "revision": card["revision"], "cost": 30}, want: "ForbiddenError"},
		{name: "rarity_unknown_card", mutation: changeCardRarityMutation, field: "changeCardRarity", token: token, input: map[string]any{"id": uuid.NewString(), "revision": "1", "rarity": "RARE"}, want: "CardNotFoundError"},
		{name: "rarity_stale_revision", mutation: changeCardRarityMutation, field: "changeCardRarity", token: token, input: map[string]any{"id": stale["id"], "revision": stale["revision"], "rarity": "RARE"}, want: "RevisionConflictError"},
		{name: "rarity_not_operator", mutation: changeCardRarityMutation, field: "changeCardRarity", token: notOperator, input: map[string]any{"id": card["id"], "revision": card["revision"], "rarity": "RARE"}, want: "ForbiddenError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := client.Post(t, tt.token, tt.mutation, map[string]any{"input": tt.input})

			require.Equal(t, http.StatusOK, status)
			require.Nil(t, body["errors"])
			require.Equal(t, tt.want, body["data"].(map[string]any)[tt.field].(map[string]any)["__typename"])
		})
	}
}

func TestChangeCardCost_ReturnsFieldTooSmallForNegative(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	result := changeCardCost(t, token, card["id"], card["revision"], -1)

	require.Equal(t, map[string]any{
		"__typename": "ValidationErrors",
		"errors":     []any{map[string]any{"__typename": "FieldTooSmall", "field": "cost", "min": float64(0)}},
	}, result)
}

const cardQuery = `query ($id: UUID!) {
	card(id: $id) {
		__typename
		... on Card { id name status cost rarity revision }
	}
}`

func TestCard_ReturnsCardOfAnyKindAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	registered := registerEachKind(t, token, testhelper.UniqueID(t))
	typenames := map[string]string{"creature": "Creature", "item": "Item", "spell": "Spell"}

	for kind, card := range registered {
		changed := changeCardCost(t, token, card["id"], card["revision"], 25)
		testhelper.Eventually(t, func(c *assert.CollectT) {
			got, err := client.TryData(t.Context(), token, cardQuery, map[string]any{"id": card["id"]}, "card")
			if assert.NoError(c, err) {
				assert.Equal(c, map[string]any{
					"__typename": typenames[kind], "id": card["id"], "name": card["name"], "status": "DRAFT",
					"cost": float64(25), "rarity": "NORMAL", "revision": changed["revision"],
				}, got)
			}
		})
	}
}

func TestCard_ReturnsResultTypePerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	notCardID := registerNonCardID(t, token)
	tests := []struct {
		name  string
		token string
		id    any
		want  string
	}{
		{name: "unknown_card", token: token, id: uuid.NewString(), want: "CardNotFoundError"},
		{name: "not_a_card", token: token, id: notCardID, want: "CardNotFoundError"},
		{name: "not_operator", token: key.Sign(t, idptest.ValidClaims("not-operator")), id: card["id"], want: "ForbiddenError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := client.Data(t, tt.token, cardQuery, map[string]any{"id": tt.id}, "card")

			require.Equal(t, tt.want, got["__typename"])
		})
	}
}

const changeCreatureElementsMutation = `mutation ($input: ChangeCreatureElementsInput!) {
	changeCreatureElements(input: $input) {
		__typename
		... on ChangeCreatureElementsSuccess { id revision }
		... on ValidationErrors { errors { __typename field } }
	}
}`

const changeCreatureStatsMutation = `mutation ($input: ChangeCreatureStatsInput!) {
	changeCreatureStats(input: $input) {
		__typename
		... on ChangeCreatureStatsSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooSmall { min } } }
	}
}`

const creatureSpecQuery = `query ($id: UUID!) {
	card(id: $id) {
		__typename
		... on Creature { id elements attack hitPoints revision }
	}
}`

func changeCreatureElements(t *testing.T, token string, id, revision any, elements []string) map[string]any {
	t.Helper()
	return client.Data(t, token, changeCreatureElementsMutation, map[string]any{"input": map[string]any{"id": id, "revision": revision, "elements": elements}}, "changeCreatureElements")
}

func changeCreatureStats(t *testing.T, token string, id, revision any, attack, hitPoints int) map[string]any {
	t.Helper()
	return client.Data(t, token, changeCreatureStatsMutation, map[string]any{"input": map[string]any{"id": id, "revision": revision, "attack": attack, "hitPoints": hitPoints}}, "changeCreatureStats")
}

func TestChangeCreatureElementsAndStats_ChangesCreatureAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	elementsChanged := changeCreatureElements(t, token, card["id"], card["revision"], []string{"WIND", "FIRE"})
	statsChanged := changeCreatureStats(t, token, card["id"], elementsChanged["revision"], 30, 50)

	require.Equal(t, "ChangeCreatureElementsSuccess", elementsChanged["__typename"])
	require.Equal(t, card["id"], elementsChanged["id"])
	require.NotEqual(t, card["revision"], elementsChanged["revision"])
	require.Equal(t, "ChangeCreatureStatsSuccess", statsChanged["__typename"])
	require.Equal(t, card["id"], statsChanged["id"])
	require.NotEqual(t, elementsChanged["revision"], statsChanged["revision"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, creatureSpecQuery, map[string]any{"id": card["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{
				"__typename": "Creature", "id": card["id"], "elements": []any{"FIRE", "WIND"},
				"attack": float64(30), "hitPoints": float64(50), "revision": statsChanged["revision"],
			}, got)
		}
	})
}

func TestChangeCreatureItemRestrictions_ChangesCreatureAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	changed := client.Data(t, token, `mutation ($input: ChangeCreatureItemRestrictionsInput!) {
		changeCreatureItemRestrictions(input: $input) { __typename ... on ChangeCreatureItemRestrictionsSuccess { id revision } ... on ValidationErrors { errors { __typename field } } }
	}`, map[string]any{"input": map[string]any{"id": card["id"], "revision": card["revision"], "itemRestrictions": []string{"SCROLL", "ARMOR"}}}, "changeCreatureItemRestrictions")
	invalid := client.Data(t, token, `mutation ($input: ChangeCreatureItemRestrictionsInput!) {
		changeCreatureItemRestrictions(input: $input) { __typename ... on ValidationErrors { errors { __typename field } } }
	}`, map[string]any{"input": map[string]any{"id": card["id"], "revision": changed["revision"], "itemRestrictions": []string{"ARMOR", "ARMOR"}}}, "changeCreatureItemRestrictions")

	require.Equal(t, "ChangeCreatureItemRestrictionsSuccess", changed["__typename"])
	require.Equal(t, card["id"], changed["id"])
	require.NotEqual(t, card["revision"], changed["revision"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{map[string]any{"__typename": "FieldInvalidFormat", "field": "itemRestrictions"}}}, invalid)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, `query ($id: UUID!) { card(id: $id) { ... on Creature { itemRestrictions revision } } }`, map[string]any{"id": card["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"itemRestrictions": []any{"ARMOR", "SCROLL"}, "revision": changed["revision"]}, got)
		}
	})
}

func TestChangeCreaturePlacementRestrictions_ChangesCreatureAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	changed := client.Data(t, token, `mutation ($input: ChangeCreaturePlacementRestrictionsInput!) {
		changeCreaturePlacementRestrictions(input: $input) { __typename ... on ChangeCreaturePlacementRestrictionsSuccess { id revision } ... on ValidationErrors { errors { __typename field } } }
	}`, map[string]any{"input": map[string]any{"id": card["id"], "revision": card["revision"], "placementRestrictions": []string{"WIND", "FIRE"}}}, "changeCreaturePlacementRestrictions")
	invalid := client.Data(t, token, `mutation ($input: ChangeCreaturePlacementRestrictionsInput!) {
		changeCreaturePlacementRestrictions(input: $input) { __typename ... on ValidationErrors { errors { __typename field } } }
	}`, map[string]any{"input": map[string]any{"id": card["id"], "revision": changed["revision"], "placementRestrictions": []string{"NEUTRAL"}}}, "changeCreaturePlacementRestrictions")

	require.Equal(t, "ChangeCreaturePlacementRestrictionsSuccess", changed["__typename"])
	require.Equal(t, card["id"], changed["id"])
	require.NotEqual(t, card["revision"], changed["revision"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{map[string]any{"__typename": "FieldInvalidFormat", "field": "placementRestrictions"}}}, invalid)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, `query ($id: UUID!) { card(id: $id) { ... on Creature { placementRestrictions revision } } }`, map[string]any{"id": card["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"placementRestrictions": []any{"FIRE", "WIND"}, "revision": changed["revision"]}, got)
		}
	})
}

const changeCreatureEffectsMutation = `mutation ($input: ChangeCreatureEffectsInput!) {
	changeCreatureEffects(input: $input) { __typename ... on ChangeCreatureEffectsSuccess { id revision } ... on ValidationErrors { errors { __typename field } } }
}`

const creatureEffectsQuery = `query ($id: UUID!) {
	card(id: $id) {
		... on Creature {
			allowedEffectKinds
			effects {
				__typename kind
				... on HitPointsModifierEffect { value }
				... on AttackOverrideEffect { minimum maximum } ... on HitPointsOverrideEffect { minimum maximum }
				... on TollMultiplierEffect { percent }
				... on NullifyReceivedDamageEffect { constraints { __typename kind ... on OpponentCreatureElementConstraint { elements } } }
				... on ReturnToHandOnDestructionEffect { destructions } ... on GainMagicOnDestructionEffect { destructions amount }
				... on UseCreatureAsItemEffect { elements }
			}
			revision
		}
	}
}`

// クリーチャーの能力は効果の並びで、アイテムと同じ効果の型で入れて読める（core#178）
func TestChangeCreatureEffects_ChangesCreatureAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "スペクター-"+testhelper.UniqueID(t))["creature"].(map[string]any)
	effects := []map[string]any{
		{"kind": "FORBID_INVASION"}, {"kind": "FORBID_MOVEMENT"}, {"kind": "HIT_POINTS_MODIFIER", "value": 20},
		{"kind": "ATTACK_OVERRIDE", "minimum": 10, "maximum": 70}, {"kind": "HIT_POINTS_OVERRIDE", "minimum": 10, "maximum": 70},
		{"kind": "TOLL_MULTIPLIER", "percent": 150}, {"kind": "STRIKE_FIRST"},
		{"kind": "NULLIFY_RECEIVED_DAMAGE", "constraints": []map[string]any{{"kind": "OPPONENT_CREATURE_ELEMENT", "elements": []string{"EARTH", "FIRE"}}}},
		{"kind": "RETURN_TO_HAND_ON_DESTRUCTION", "destructions": []string{"DEFENDING", "INVADING"}},
		{"kind": "GAIN_MAGIC_ON_DESTRUCTION", "destructions": []string{"BOARD"}, "amount": 200},
		{"kind": "USE_CREATURE_AS_ITEM", "elements": []string{"NEUTRAL", "EARTH"}},
	}

	changed := client.Data(t, token, changeCreatureEffectsMutation, map[string]any{"input": map[string]any{"id": card["id"], "revision": card["revision"], "effects": effects}}, "changeCreatureEffects")

	require.Equal(t, "ChangeCreatureEffectsSuccess", changed["__typename"])
	require.Equal(t, card["id"], changed["id"])
	require.NotEqual(t, card["revision"], changed["revision"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, creatureEffectsQuery, map[string]any{"id": card["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{
				"allowedEffectKinds": []any{
					"ATTACK_MODIFIER", "HIT_POINTS_MODIFIER", "ATTACK_OVERRIDE", "HIT_POINTS_OVERRIDE", "STRIKE_FIRST", "STRIKE_LAST",
					"NULLIFY_RECEIVED_DAMAGE", "TOLL_MULTIPLIER", "FORBID_INVASION", "FORBID_MOVEMENT",
					"RETURN_TO_HAND_ON_DESTRUCTION", "GAIN_MAGIC_ON_DESTRUCTION", "USE_CREATURE_AS_ITEM",
				},
				"effects": []any{
					map[string]any{"__typename": "ForbidInvasionEffect", "kind": "FORBID_INVASION"},
					map[string]any{"__typename": "ForbidMovementEffect", "kind": "FORBID_MOVEMENT"},
					map[string]any{"__typename": "HitPointsModifierEffect", "kind": "HIT_POINTS_MODIFIER", "value": float64(20)},
					map[string]any{"__typename": "AttackOverrideEffect", "kind": "ATTACK_OVERRIDE", "minimum": float64(10), "maximum": float64(70)},
					map[string]any{"__typename": "HitPointsOverrideEffect", "kind": "HIT_POINTS_OVERRIDE", "minimum": float64(10), "maximum": float64(70)},
					map[string]any{"__typename": "TollMultiplierEffect", "kind": "TOLL_MULTIPLIER", "percent": float64(150)},
					map[string]any{"__typename": "StrikeFirstEffect", "kind": "STRIKE_FIRST"},
					map[string]any{"__typename": "NullifyReceivedDamageEffect", "kind": "NULLIFY_RECEIVED_DAMAGE", "constraints": []any{
						map[string]any{"__typename": "OpponentCreatureElementConstraint", "kind": "OPPONENT_CREATURE_ELEMENT", "elements": []any{"FIRE", "EARTH"}},
					}},
					// 発動する破壊は侵略・守る・ボードの順にそろう
					map[string]any{"__typename": "ReturnToHandOnDestructionEffect", "kind": "RETURN_TO_HAND_ON_DESTRUCTION", "destructions": []any{"INVADING", "DEFENDING"}},
					map[string]any{"__typename": "GainMagicOnDestructionEffect", "kind": "GAIN_MAGIC_ON_DESTRUCTION", "destructions": []any{"BOARD"}, "amount": float64(200)},
					// 援護（アイテムとして使えるクリーチャーの属性）は火・地・水・風・無の順にそろう
					map[string]any{"__typename": "UseCreatureAsItemEffect", "kind": "USE_CREATURE_AS_ITEM", "elements": []any{"EARTH", "NEUTRAL"}},
				},
				"revision": changed["revision"],
			}, got)
		}
	})
}

func TestChangeCreatureEffects_RejectsInvalidInputAtEachField(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)
	change := func(effects []map[string]any) map[string]any {
		return client.Data(t, token, changeCreatureEffectsMutation, map[string]any{"input": map[string]any{"id": card["id"], "revision": card["revision"], "effects": effects}}, "changeCreatureEffects")
	}

	invalid := change([]map[string]any{
		{"kind": "HIT_POINTS_MODIFIER"},
		{"kind": "HIT_POINTS_OVERRIDE", "minimum": 0, "maximum": 70},
		{"kind": "ATTACK_OVERRIDE", "minimum": 20, "maximum": 10},
		{"kind": "RETURN_TO_HAND_ON_DESTRUCTION", "destructions": []string{}},
		{"kind": "GAIN_MAGIC_ON_DESTRUCTION", "destructions": []string{"BOARD"}, "amount": 0},
		{"kind": "USE_CREATURE_AS_ITEM", "elements": []string{}},
		{"kind": "NULLIFY_OPPONENT_TERRAIN_EFFECT"},
	})
	conflicted := change([]map[string]any{{"kind": "STRIKE_FIRST"}, {"kind": "STRIKE_LAST"}})
	notAllowed := change([]map[string]any{{"kind": "NULLIFY_OPPONENT_TERRAIN_EFFECT"}})

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldInvalidFormat", "field": "effects.0"},
		map[string]any{"__typename": "FieldTooSmall", "field": "effects.1.minimum"},
		map[string]any{"__typename": "FieldTooSmall", "field": "effects.2.maximum"},
		map[string]any{"__typename": "FieldInvalidFormat", "field": "effects.3.destructions"},
		map[string]any{"__typename": "FieldTooSmall", "field": "effects.4.amount"},
		map[string]any{"__typename": "FieldInvalidFormat", "field": "effects.5.elements"},
	}}, invalid)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{map[string]any{"__typename": "FieldInvalidFormat", "field": "effects"}}}, conflicted)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{map[string]any{"__typename": "FieldInvalidFormat", "field": "effects.0"}}}, notAllowed)
}

// 登録した直後の性能は、登録の結果にも出る
func TestRegisterCreature_ReturnsDefaultSpec(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	got := client.Data(t, token, `mutation ($input: RegisterCreatureInput!) {
		registerCreature(input: $input) { ... on RegisterCreatureSuccess { creature { elements attack hitPoints } } }
	}`, map[string]any{"input": map[string]any{"name": "ドラゴン-" + testhelper.UniqueID(t)}}, "registerCreature")

	require.Equal(t, map[string]any{"creature": map[string]any{"elements": []any{"NEUTRAL"}, "attack": float64(10), "hitPoints": float64(10)}}, got)
}

func TestChangeCreatureElementsAndStats_ReturnResultTypePerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	item := registerItem(t, token, "ポーション-"+id)["item"].(map[string]any)
	// 性能の変更で古くする（公開はライフサイクルの状態の境界なので、性能の revision を古くしない）
	stale := registerCreature(t, token, "ウルフ-"+id)["creature"].(map[string]any)
	require.Equal(t, "ChangeCardCostSuccess", changeCardCost(t, token, stale["id"], stale["revision"], 20)["__typename"])
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	elements := func(token string, id, revision any, values ...string) (string, string, map[string]any, string) {
		return changeCreatureElementsMutation, "changeCreatureElements", map[string]any{"id": id, "revision": revision, "elements": append([]string{}, values...)}, token
	}
	stats := func(token string, id, revision any, attack, hitPoints int) (string, string, map[string]any, string) {
		return changeCreatureStatsMutation, "changeCreatureStats", map[string]any{"id": id, "revision": revision, "attack": attack, "hitPoints": hitPoints}, token
	}
	type call func() (mutation, field string, input map[string]any, token string)
	tests := []struct {
		name string
		call call
		want string
	}{
		{name: "elements_unknown_card", call: func() (string, string, map[string]any, string) { return elements(token, uuid.NewString(), "1", "FIRE") }, want: "CardNotFoundError"},
		{name: "elements_not_a_creature", call: func() (string, string, map[string]any, string) {
			return elements(token, item["id"], item["revision"], "FIRE")
		}, want: "CardNotFoundError"},
		{name: "elements_stale_revision", call: func() (string, string, map[string]any, string) {
			return elements(token, stale["id"], stale["revision"], "FIRE")
		}, want: "RevisionConflictError"},
		{name: "elements_empty", call: func() (string, string, map[string]any, string) { return elements(token, card["id"], card["revision"]) }, want: "ValidationErrors"},
		{name: "elements_neutral_mixed", call: func() (string, string, map[string]any, string) {
			return elements(token, card["id"], card["revision"], "NEUTRAL", "FIRE")
		}, want: "ValidationErrors"},
		{name: "elements_duplicated", call: func() (string, string, map[string]any, string) {
			return elements(token, card["id"], card["revision"], "FIRE", "FIRE")
		}, want: "ValidationErrors"},
		{name: "elements_not_operator", call: func() (string, string, map[string]any, string) {
			return elements(notOperator, card["id"], card["revision"], "FIRE")
		}, want: "ForbiddenError"},
		{name: "stats_unknown_card", call: func() (string, string, map[string]any, string) { return stats(token, uuid.NewString(), "1", 30, 50) }, want: "CardNotFoundError"},
		{name: "stats_not_a_creature", call: func() (string, string, map[string]any, string) {
			return stats(token, item["id"], item["revision"], 30, 50)
		}, want: "CardNotFoundError"},
		{name: "stats_stale_revision", call: func() (string, string, map[string]any, string) {
			return stats(token, stale["id"], stale["revision"], 30, 50)
		}, want: "RevisionConflictError"},
		{name: "stats_negative_attack", call: func() (string, string, map[string]any, string) {
			return stats(token, card["id"], card["revision"], -1, 50)
		}, want: "ValidationErrors"},
		{name: "stats_zero_hit_points", call: func() (string, string, map[string]any, string) {
			return stats(token, card["id"], card["revision"], 30, 0)
		}, want: "ValidationErrors"},
		{name: "stats_not_operator", call: func() (string, string, map[string]any, string) {
			return stats(notOperator, card["id"], card["revision"], 30, 50)
		}, want: "ForbiddenError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutation, field, input, token := tt.call()

			status, body := client.Post(t, token, mutation, map[string]any{"input": input})

			require.Equal(t, http.StatusOK, status)
			require.Nil(t, body["errors"])
			require.Equal(t, tt.want, body["data"].(map[string]any)[field].(map[string]any)["__typename"])
		})
	}
}

func TestChangeCreatureStats_ReturnsFieldTooSmallPerField(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	result := changeCreatureStats(t, token, card["id"], card["revision"], -1, 0)

	require.Equal(t, map[string]any{
		"__typename": "ValidationErrors",
		"errors": []any{
			map[string]any{"__typename": "FieldTooSmall", "field": "attack", "min": float64(0)},
			map[string]any{"__typename": "FieldTooSmall", "field": "hitPoints", "min": float64(1)},
		},
	}, result)
}

const changeItemCategoryMutation = `mutation ($input: ChangeItemCategoryInput!) {
	changeItemCategory(input: $input) {
		__typename
		... on ChangeItemCategorySuccess { id revision }
	}
}`

const changeItemEffectsMutation = `mutation ($input: ChangeItemEffectsInput!) {
	changeItemEffects(input: $input) {
		__typename
		... on ChangeItemEffectsSuccess { id revision }
		... on ValidationErrors { errors { __typename field ... on FieldTooSmall { min } } }
	}
}`

const itemEffectsQuery = `query ($id: UUID!) {
	card(id: $id) {
		__typename
		... on Item {
			category
			allowedEffectKinds
			effects {
				__typename kind
				... on AttackOverrideEffect { minimum maximum }
				... on AttackMultiplierEffect { percent constraints { __typename kind ... on OpponentCreatureElementConstraint { elements } } }
			}
		}
	}
}`

// 変えた分類と効果が登録の結果の既定の値を置き換え、カードの詳細で読める
func TestItem_CategoryAndEffectsCanBeChangedWhileDraft(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerItem(t, token, "まきもの-"+id)["item"].(map[string]any)
	require.Equal(t, "WEAPON", registered["category"])
	require.Equal(t, []any{}, registered["effects"])
	require.Equal(t, []any{"ATTACK_MODIFIER", "ATTACK_MULTIPLIER"}, registered["allowedEffectKinds"])

	categorized := client.Data(t, token, changeItemCategoryMutation, map[string]any{"input": map[string]any{"id": registered["id"], "revision": registered["revision"], "category": "SCROLL"}}, "changeItemCategory")
	require.Equal(t, "ChangeItemCategorySuccess", categorized["__typename"])
	effects := []map[string]any{
		{"kind": "ATTACK_OVERRIDE", "minimum": 30, "maximum": 30},
		{"kind": "NULLIFY_OPPONENT_TERRAIN_EFFECT"},
		{"kind": "ATTACK_MULTIPLIER", "percent": 150, "constraints": []map[string]any{{"kind": "OPPONENT_CREATURE_ELEMENT", "elements": []string{"WATER", "FIRE"}}}},
	}
	changed := client.Data(t, token, changeItemEffectsMutation, map[string]any{"input": map[string]any{"id": registered["id"], "revision": categorized["revision"], "effects": effects}}, "changeItemEffects")
	require.Equal(t, "ChangeItemEffectsSuccess", changed["__typename"])
	require.NotEqual(t, registered["revision"], categorized["revision"])
	require.NotEqual(t, categorized["revision"], changed["revision"])

	testhelper.Eventually(t, func(c *assert.CollectT) {
		card, err := client.TryData(t.Context(), token, itemEffectsQuery, map[string]any{"id": registered["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"__typename": "Item", "category": "SCROLL", "allowedEffectKinds": []any{"ATTACK_OVERRIDE", "ATTACK_MULTIPLIER", "NULLIFY_OPPONENT_TERRAIN_EFFECT"}, "effects": []any{
				map[string]any{"__typename": "AttackOverrideEffect", "kind": "ATTACK_OVERRIDE", "minimum": float64(30), "maximum": float64(30)},
				map[string]any{"__typename": "NullifyOpponentTerrainEffect", "kind": "NULLIFY_OPPONENT_TERRAIN_EFFECT"},
				map[string]any{"__typename": "AttackMultiplierEffect", "kind": "ATTACK_MULTIPLIER", "percent": float64(150), "constraints": []any{
					map[string]any{"__typename": "OpponentCreatureElementConstraint", "kind": "OPPONENT_CREATURE_ELEMENT", "elements": []any{"FIRE", "WATER"}},
				}},
			}}, card)
		}
	})
}

func TestItem_EffectsAreRejectedWhenInvalidOrNotAllowed(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerItem(t, token, "ぶき-"+id)["item"].(map[string]any)
	input := func(effects []map[string]any) map[string]any {
		return map[string]any{"input": map[string]any{"id": registered["id"], "revision": registered["revision"], "effects": effects}}
	}

	invalid := client.Data(t, token, changeItemEffectsMutation, input([]map[string]any{{"kind": "ATTACK_MULTIPLIER", "percent": 0}}), "changeItemEffects")
	notAllowed := client.Data(t, token, changeItemEffectsMutation, input([]map[string]any{{"kind": "HIT_POINTS_MODIFIER", "value": 10}}), "changeItemEffects")

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldTooSmall", "field": "effects.0.percent", "min": float64(1)},
	}}, invalid)
	require.Equal(t, "ItemEffectNotAllowedError", notAllowed["__typename"])
}

func TestItem_CategoryAndEffectsAreRejectedForOtherThanAnItem(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	creature := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	notAnItem := client.Data(t, token, changeItemCategoryMutation, map[string]any{"input": map[string]any{"id": creature["id"], "revision": creature["revision"], "category": "ARMOR"}}, "changeItemCategory")

	require.Equal(t, "CardNotFoundError", notAnItem["__typename"])
}

// 性能はどの状態でも変えられる（公開した後に直せるようにする。core#223）
func TestChangeCardSpec_AcceptsPublishedAndRetiredCards(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	creature := registerPublishedCreature(t, token, "ドラゴン-"+id)
	item := registerItem(t, token, "かぶと-"+id)["item"].(map[string]any)
	retired := retireCard(t, token, item["id"], publishCard(t, token, item["id"], item["revision"])["revision"])
	require.Equal(t, "RetireCardSuccess", retired["__typename"])

	cost := changeCardCost(t, token, creature["id"], creature["revision"], 30)
	elements := client.Data(t, token, changeCreatureElementsMutation, map[string]any{"input": map[string]any{"id": creature["id"], "revision": cost["revision"], "elements": []string{"FIRE"}}}, "changeCreatureElements")
	stats := client.Data(t, token, changeCreatureStatsMutation, map[string]any{"input": map[string]any{"id": creature["id"], "revision": elements["revision"], "attack": 30, "hitPoints": 50}}, "changeCreatureStats")
	category := client.Data(t, token, changeItemCategoryMutation, map[string]any{"input": map[string]any{"id": item["id"], "revision": retired["revision"], "category": "ARMOR"}}, "changeItemCategory")

	require.Equal(t, "ChangeCardCostSuccess", cost["__typename"])
	require.Equal(t, "ChangeCreatureElementsSuccess", elements["__typename"])
	require.Equal(t, "ChangeCreatureStatsSuccess", stats["__typename"])
	require.Equal(t, "ChangeItemCategorySuccess", category["__typename"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, cardQuery, map[string]any{"id": creature["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, "PUBLISHED", got["status"])
			assert.EqualValues(c, 30, got["cost"])
			assert.Equal(c, stats["revision"], got["revision"])
		}
	})
}

func TestChangeSpellEffect_ChangesSpellAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerSpell(t, token, "ホープ-"+testhelper.UniqueID(t))["spell"].(map[string]any)

	changed := changeSpellEffect(t, token, card["id"], card["revision"], map[string]any{"drawCards": map[string]any{"count": 2}})

	require.Equal(t, "ChangeSpellEffectSuccess", changed["__typename"])
	require.Equal(t, card["id"], changed["id"])
	require.NotEqual(t, card["revision"], changed["revision"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, `query ($id: UUID!) { card(id: $id) { ... on Spell { effect { __typename ... on DrawCardsSpellEffect { count } } revision } } }`, map[string]any{"id": card["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"effect": map[string]any{"__typename": "DrawCardsSpellEffect", "count": float64(2)}, "revision": changed["revision"]}, got)
		}
	})
	// null は効果なしに戻す
	cleared := changeSpellEffect(t, token, card["id"], changed["revision"], nil)
	require.Equal(t, "ChangeSpellEffectSuccess", cleared["__typename"])
	require.NotEqual(t, changed["revision"], cleared["revision"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, `query ($id: UUID!) { card(id: $id) { ... on Spell { effect { __typename } revision } } }`, map[string]any{"id": card["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"effect": nil, "revision": cleared["revision"]}, got)
		}
	})
}

func TestChangeSpellEffect_ReturnsResultTypePerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	spell := registerSpell(t, token, "ホープ-"+id)["spell"].(map[string]any)
	creature := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)

	tooSmall := changeSpellEffect(t, token, spell["id"], spell["revision"], map[string]any{"drawCards": map[string]any{"count": 0}})
	noKind := changeSpellEffect(t, token, spell["id"], spell["revision"], map[string]any{})
	twoKinds := changeSpellEffect(t, token, spell["id"], spell["revision"], map[string]any{"gainMagic": map[string]any{"perLap": 100}, "multipleDice": map[string]any{"count": 2, "turns": 1}})
	notASpell := changeSpellEffect(t, token, creature["id"], creature["revision"], nil)

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{map[string]any{"__typename": "FieldTooSmall", "field": "effect.drawCards.count", "min": float64(1)}}}, tooSmall)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{map[string]any{"__typename": "FieldInvalidFormat", "field": "effect"}}}, noKind)
	require.Equal(t, noKind, twoKinds)
	require.Equal(t, "CardNotFoundError", notASpell["__typename"])
}

// 公開中のスペルも効果を外せる（効果が要るかは使うときに確かめる。2026-12-11 オーナー。core#223）
func TestChangeSpellEffect_RemovesTheEffectOfAPublishedSpell(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	spell := registerSpell(t, token, "フライ-"+testhelper.UniqueID(t))["spell"].(map[string]any)
	effective := changeSpellEffect(t, token, spell["id"], spell["revision"], map[string]any{"multipleDice": map[string]any{"count": 2, "turns": 1}})
	publishedRevision := publishCard(t, token, spell["id"], effective["revision"])["revision"]

	cleared := changeSpellEffect(t, token, spell["id"], publishedRevision, nil)

	require.Equal(t, "ChangeSpellEffectSuccess", cleared["__typename"])
}

func TestChangeSpellEffect_ReturnsEachKindAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	mana := registerSpell(t, token, "マナ-"+id)["spell"].(map[string]any)
	fly := registerSpell(t, token, "フライ-"+id)["spell"].(map[string]any)
	holyWord := registerSpell(t, token, "ホーリーワード6-"+id)["spell"].(map[string]any)

	require.Equal(t, "ChangeSpellEffectSuccess", changeSpellEffect(t, token, mana["id"], mana["revision"], map[string]any{"gainMagic": map[string]any{"perLap": 100}})["__typename"])
	require.Equal(t, "ChangeSpellEffectSuccess", changeSpellEffect(t, token, fly["id"], fly["revision"], map[string]any{"multipleDice": map[string]any{"count": 2, "turns": 1}})["__typename"])
	require.Equal(t, "ChangeSpellEffectSuccess", changeSpellEffect(t, token, holyWord["id"], holyWord["revision"], map[string]any{"fixedDice": map[string]any{"value": 6, "turns": 1}})["__typename"])

	const effectQuery = `query ($id: UUID!) { card(id: $id) { ... on Spell { effect { __typename ... on GainMagicSpellEffect { perLap } ... on MultipleDiceSpellEffect { count turns } ... on FixedDiceSpellEffect { value turns } ... on DamageSpellEffect { amount } } } } }`
	testhelper.Eventually(t, func(c *assert.CollectT) {
		gotMana, err := client.TryData(t.Context(), token, effectQuery, map[string]any{"id": mana["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"effect": map[string]any{"__typename": "GainMagicSpellEffect", "perLap": float64(100)}}, gotMana)
		}
		gotFly, err := client.TryData(t.Context(), token, effectQuery, map[string]any{"id": fly["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"effect": map[string]any{"__typename": "MultipleDiceSpellEffect", "count": float64(2), "turns": float64(1)}}, gotFly)
		}
		gotHolyWord, err := client.TryData(t.Context(), token, effectQuery, map[string]any{"id": holyWord["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, map[string]any{"effect": map[string]any{"__typename": "FixedDiceSpellEffect", "value": float64(6), "turns": float64(1)}}, gotHolyWord)
		}
	})
}

func TestPublishCard_PublishesASpellWithoutEffect(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	spell := registerSpell(t, token, "マジックボルト-"+testhelper.UniqueID(t))["spell"].(map[string]any)

	result := client.Data(t, token, `mutation ($input: PublishCardInput!) { publishCard(input: $input) { __typename } }`, map[string]any{"input": map[string]any{"id": spell["id"], "revision": spell["revision"]}}, "publishCard")

	require.Equal(t, "PublishCardSuccess", result["__typename"])
}
