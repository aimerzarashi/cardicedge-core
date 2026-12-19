package studio_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

func TestCards_ListsRegisteredCreature(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)

	connection := waitCards(t, token, id, 1)

	edge := connection["edges"].([]any)[0].(map[string]any)
	require.Equal(t, "CardConnection", connection["__typename"])
	require.Equal(t, map[string]any{
		"__typename":   "Creature",
		"id":           registered["id"],
		"name":         registered["name"],
		"availability": "AVAILABLE",
		"publication":  "UNPUBLISHED",
		"cost":         float64(10),
		"rarity":       "NORMAL",
		"revision":     registered["revision"],
		"registeredAt": registered["registeredAt"],
		"updatedAt":    registered["updatedAt"],
	}, edge["node"])
	require.NotEmpty(t, edge["cursor"])
	require.Equal(t, map[string]any{
		"hasNextPage":     false,
		"hasPreviousPage": false,
		"startCursor":     edge["cursor"],
		"endCursor":       edge["cursor"],
	}, connection["pageInfo"])
}

func TestCards_ListsRegisteredItem(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerItem(t, token, "ポーション-"+id)["item"].(map[string]any)

	connection := waitCards(t, token, id, 1)

	edge := connection["edges"].([]any)[0].(map[string]any)
	require.Equal(t, map[string]any{
		"__typename":   "Item",
		"id":           registered["id"],
		"name":         registered["name"],
		"availability": "AVAILABLE",
		"publication":  "UNPUBLISHED",
		"cost":         float64(10),
		"rarity":       "NORMAL",
		"revision":     registered["revision"],
		"registeredAt": registered["registeredAt"],
		"updatedAt":    registered["updatedAt"],
	}, edge["node"])
}

func TestCards_ListsRegisteredSpell(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerSpell(t, token, "ファイアボール-"+id)["spell"].(map[string]any)

	connection := waitCards(t, token, id, 1)

	edge := connection["edges"].([]any)[0].(map[string]any)
	require.Equal(t, map[string]any{
		"__typename":   "Spell",
		"id":           registered["id"],
		"name":         registered["name"],
		"availability": "AVAILABLE",
		"publication":  "UNPUBLISHED",
		"cost":         float64(10),
		"rarity":       "NORMAL",
		"revision":     registered["revision"],
		"registeredAt": registered["registeredAt"],
		"updatedAt":    registered["updatedAt"],
	}, edge["node"])
}

func TestCards_PagesForwardFromAfterCursor(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registerCreature(t, token, "a-"+id)
	registerCreature(t, token, "b-"+id)
	waitCards(t, token, id, 2)
	filter := map[string]any{"nameContains": id}

	first := listCards(t, token, map[string]any{"filter": filter, "first": 1})
	firstPage := first["pageInfo"].(map[string]any)
	second := listCards(t, token, map[string]any{"filter": filter, "first": 1, "after": firstPage["endCursor"]})
	secondPage := second["pageInfo"].(map[string]any)

	require.Equal(t, []string{"a-" + id}, cardNames(first))
	require.Equal(t, true, firstPage["hasNextPage"])
	require.Equal(t, false, firstPage["hasPreviousPage"])
	require.Equal(t, []string{"b-" + id}, cardNames(second))
	require.Equal(t, false, secondPage["hasNextPage"])
	require.Equal(t, true, secondPage["hasPreviousPage"])
}

// 種類を指定しなければすべての種類、指定すればその種類だけ
func TestCards_FiltersByTypesOnlyWhenGiven(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registerCreature(t, token, "ドラゴン-"+id)
	waitCards(t, token, id, 1)
	tests := []struct {
		name   string
		filter map[string]any
		want   []string
	}{
		{name: "without_types", filter: map[string]any{"nameContains": id}, want: []string{"ドラゴン-" + id}},
		{name: "creature", filter: map[string]any{"nameContains": id, "types": []string{"CREATURE"}}, want: []string{"ドラゴン-" + id}},
		{name: "other_types", filter: map[string]any{"nameContains": id, "types": []string{"ITEM", "SPELL"}}, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			connection := listCards(t, token, map[string]any{"filter": tt.filter})

			require.Equal(t, tt.want, cardNames(connection))
		})
	}
}

func TestCards_ReturnsForbiddenErrorForNonOperator(t *testing.T) {
	t.Parallel()

	result := listCards(t, key.Sign(t, idptest.ValidClaims("not-operator")), nil)

	require.Equal(t, "ForbiddenError", result["__typename"])
}

// 入れ子の入力は、項目の場所（filter.nameContains 等）で返す
func TestCards_ReturnsFieldErrorPerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	tests := []struct {
		name      string
		variables map[string]any
		want      map[string]any
	}{
		{name: "first_below_min", variables: map[string]any{"first": 0}, want: map[string]any{"__typename": "FieldOutOfRange", "field": "first", "min": float64(1), "max": float64(100)}},
		{name: "first_above_max", variables: map[string]any{"first": 101}, want: map[string]any{"__typename": "FieldOutOfRange", "field": "first", "min": float64(1), "max": float64(100)}},
		{name: "malformed_after", variables: map[string]any{"after": "not-a-cursor"}, want: map[string]any{"__typename": "FieldInvalidFormat", "field": "after"}},
		{name: "blank_name_contains", variables: map[string]any{"filter": map[string]any{"nameContains": " "}}, want: map[string]any{"__typename": "FieldRequired", "field": "filter.nameContains"}},
		{name: "too_long_name_contains", variables: map[string]any{"filter": map[string]any{"nameContains": strings.Repeat("あ", 51)}}, want: map[string]any{"__typename": "FieldTooLong", "field": "filter.nameContains", "max": float64(50)}},
		{name: "empty_types", variables: map[string]any{"filter": map[string]any{"types": []string{}}}, want: map[string]any{"__typename": "FieldRequired", "field": "filter.types"}},
		{name: "empty_availabilities", variables: map[string]any{"filter": map[string]any{"availabilities": []string{}}}, want: map[string]any{"__typename": "FieldRequired", "field": "filter.availabilities"}},
		{name: "empty_publications", variables: map[string]any{"filter": map[string]any{"publications": []string{}}}, want: map[string]any{"__typename": "FieldRequired", "field": "filter.publications"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := listCards(t, token, tt.variables)

			require.Equal(t, "ValidationErrors", result["__typename"])
			require.Equal(t, []any{tt.want}, result["errors"])
		})
	}
}
