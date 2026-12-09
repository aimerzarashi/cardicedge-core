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

// 効果の無いスペルは公開できないので、公開の前に効果を入れる
func makePublishable(t *testing.T, token string, registered map[string]map[string]any) {
	t.Helper()
	spell := registered["spell"]
	changed := changeSpellEffect(t, token, spell["id"], spell["revision"], map[string]any{"drawCards": map[string]any{"count": 1}})
	require.Equal(t, "ChangeSpellEffectSuccess", changed["__typename"])
	require.NotEqual(t, spell["revision"], changed["revision"])
	spell["revision"] = changed["revision"]
}

func waitCardStatuses(t *testing.T, token, id, status string, revisions map[any]any) map[string]any {
	t.Helper()
	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, cardsQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "cards")
		if !assert.NoError(c, err) {
			return
		}
		edges := connection["edges"].([]any)
		assert.Len(c, edges, len(revisions))
		for _, edge := range edges {
			node := edge.(map[string]any)["node"].(map[string]any)
			assert.Equal(c, status, node["status"])
			assert.Equal(c, revisions[node["id"]], node["revision"])
		}
	})
	return connection
}

func changeStatusOfEachKind(t *testing.T, token string, current map[string]map[string]any, wantTypename string, op func(t *testing.T, token string, id, revision any) map[string]any) map[any]any {
	t.Helper()
	revisions := map[any]any{}
	for _, card := range current {
		changed := op(t, token, card["id"], card["revision"])
		require.Equal(t, wantTypename, changed["__typename"])
		require.Equal(t, card["id"], changed["id"])
		require.NotEqual(t, card["revision"], changed["revision"])
		card["revision"] = changed["revision"]
		revisions[card["id"]] = changed["revision"]
	}
	return revisions
}

func TestPublishCard_PublishesAndRetiresCardOfAnyKind(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerEachKind(t, token, id)
	makePublishable(t, token, registered)

	published := changeStatusOfEachKind(t, token, registered, "PublishCardSuccess", publishCard)
	waitCardStatuses(t, token, id, "PUBLISHED", published)
	retired := changeStatusOfEachKind(t, token, registered, "RetireCardSuccess", retireCard)
	waitCardStatuses(t, token, id, "RETIRED", retired)
	republished := changeStatusOfEachKind(t, token, registered, "PublishCardSuccess", publishCard)
	waitCardStatuses(t, token, id, "PUBLISHED", republished)
}

// 変わらない操作は成功し、revision を進めない
func TestPublishCard_KeepsRevisionWhenStatusIsUnchanged(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)
	published := publishCard(t, token, card["id"], card["revision"])

	publishedAgain := publishCard(t, token, card["id"], published["revision"])
	retired := retireCard(t, token, card["id"], published["revision"])
	retiredAgain := retireCard(t, token, card["id"], retired["revision"])

	require.Equal(t, published, publishedAgain)
	require.Equal(t, retired, retiredAgain)
}

func TestPublishCard_ReturnsResultTypePerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	notCardID := registerNonCardID(t, token)
	stale := registerItem(t, token, "ポーション-"+id)["item"].(map[string]any)
	publishCard(t, token, stale["id"], stale["revision"])
	tests := []struct {
		name     string
		mutation string
		field    string
		token    string
		input    map[string]any
		want     string
	}{
		{name: "publish_unknown_card", mutation: publishCardMutation, field: "publishCard", token: token, input: map[string]any{"id": uuid.NewString(), "revision": "1"}, want: "CardNotFoundError"},
		{name: "publish_not_a_card", mutation: publishCardMutation, field: "publishCard", token: token, input: map[string]any{"id": notCardID, "revision": "1"}, want: "CardNotFoundError"},
		{name: "publish_stale_revision", mutation: publishCardMutation, field: "publishCard", token: token, input: map[string]any{"id": stale["id"], "revision": stale["revision"]}, want: "RevisionConflictError"},
		{name: "publish_not_operator", mutation: publishCardMutation, field: "publishCard", token: key.Sign(t, idptest.ValidClaims("not-operator")), input: map[string]any{"id": card["id"], "revision": card["revision"]}, want: "ForbiddenError"},
		{name: "retire_unknown_card", mutation: retireCardMutation, field: "retireCard", token: token, input: map[string]any{"id": uuid.NewString(), "revision": "1"}, want: "CardNotFoundError"},
		{name: "retire_not_a_card", mutation: retireCardMutation, field: "retireCard", token: token, input: map[string]any{"id": notCardID, "revision": "1"}, want: "CardNotFoundError"},
		{name: "retire_stale_revision", mutation: retireCardMutation, field: "retireCard", token: token, input: map[string]any{"id": stale["id"], "revision": stale["revision"]}, want: "RevisionConflictError"},
		{name: "retire_draft", mutation: retireCardMutation, field: "retireCard", token: token, input: map[string]any{"id": card["id"], "revision": card["revision"]}, want: "InvalidCardStatusTransitionError"},
		{name: "retire_not_operator", mutation: retireCardMutation, field: "retireCard", token: key.Sign(t, idptest.ValidClaims("not-operator")), input: map[string]any{"id": card["id"], "revision": card["revision"]}, want: "ForbiddenError"},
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

// 指定が無ければすべての状態、指定すればその状態だけ
func TestCards_FiltersByStatusesOnlyWhenGiven(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registerCreature(t, token, "下書き-"+id)
	publishedOnly := registerCreature(t, token, "公開-"+id)["creature"].(map[string]any)
	publishCard(t, token, publishedOnly["id"], publishedOnly["revision"])
	retired := registerCreature(t, token, "終了-"+id)["creature"].(map[string]any)
	published := publishCard(t, token, retired["id"], retired["revision"])
	retireCard(t, token, retired["id"], published["revision"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		connection, err := client.TryData(t.Context(), token, cardsQuery, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": []string{"RETIRED"}}}, "cards")
		if assert.NoError(c, err) {
			assert.Equal(c, []string{"終了-" + id}, cardNames(connection))
		}
	})
	waitCards(t, token, id, 3)
	tests := []struct {
		name     string
		statuses []string
		want     []string
	}{
		{name: "draft", statuses: []string{"DRAFT"}, want: []string{"下書き-" + id}},
		{name: "published", statuses: []string{"PUBLISHED"}, want: []string{"公開-" + id}},
		{name: "draft_and_retired", statuses: []string{"DRAFT", "RETIRED"}, want: []string{"下書き-" + id, "終了-" + id}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			connection := listCards(t, token, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": tt.statuses}})

			require.Equal(t, tt.want, cardNames(connection))
		})
	}
	require.Len(t, cardNames(listCards(t, token, map[string]any{"filter": map[string]any{"nameContains": id}})), 3)
}
