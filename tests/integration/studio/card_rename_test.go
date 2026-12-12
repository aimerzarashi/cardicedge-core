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

const renameCardMutation = `mutation ($input: RenameCardInput!) {
	renameCard(input: $input) {
		__typename
		... on RenameCardSuccess { id revision }
	}
}`

func renameCard(t *testing.T, token string, id, revision any, name string) map[string]any {
	t.Helper()
	return client.Data(t, token, renameCardMutation, map[string]any{"input": map[string]any{"id": id, "revision": revision, "name": name}}, "renameCard")
}

// どの状態のカードでも名前を変えられ、詳細は変えた名前と revision になる
func TestRenameCard_RenamesCardOfAnyStatusAfterProjected(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	draft := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	published := registerItem(t, token, "ポーション-"+id)["item"].(map[string]any)
	publishedRevision := publishCard(t, token, published["id"], published["revision"])["revision"]

	renamedDraft := renameCard(t, token, draft["id"], draft["revision"], "ワイバーン-"+id)
	renamedPublished := renameCard(t, token, published["id"], publishedRevision, "エリクサー-"+id)

	require.Equal(t, "RenameCardSuccess", renamedDraft["__typename"])
	require.Equal(t, "RenameCardSuccess", renamedPublished["__typename"])
	want := map[any][2]any{
		draft["id"]:     {"ワイバーン-" + id, renamedDraft["revision"]},
		published["id"]: {"エリクサー-" + id, renamedPublished["revision"]},
	}
	testhelper.Eventually(t, func(c *assert.CollectT) {
		for cardID, nameAndRevision := range want {
			card, err := client.TryData(t.Context(), token, cardQuery, map[string]any{"id": cardID}, "card")
			if !assert.NoError(c, err) {
				return
			}
			assert.Equal(c, nameAndRevision[0], card["name"])
			assert.Equal(c, nameAndRevision[1], card["revision"])
		}
	})
}

// 比べるのは操作が読む境界だけなので、名前を変えても、名前を変える前に見た revision で性能を変えられる
func TestRenameCard_DoesNotMakeTheRevisionStaleForSpecChanges(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	require.Equal(t, "RenameCardSuccess", renameCard(t, token, card["id"], card["revision"], "ワイバーン-"+id)["__typename"])

	costChanged := changeCardCost(t, token, card["id"], card["revision"], 30)

	require.Equal(t, "ChangeCardCostSuccess", costChanged["__typename"])
}

func TestRenameCard_ReturnsResultTypePerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	other := registerSpell(t, token, "ファイア-"+id)["spell"].(map[string]any)
	renamed := registerItem(t, token, "ポーション-"+id)["item"].(map[string]any)
	require.Equal(t, "RenameCardSuccess", renameCard(t, token, renamed["id"], renamed["revision"], "エリクサー-"+id)["__typename"])
	notCardID := registerNonCardID(t, token)
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	tests := []struct {
		name  string
		token string
		input map[string]any
		want  string
	}{
		{name: "unknown_card", token: token, input: map[string]any{"id": uuid.NewString(), "revision": "1", "name": "ワイバーン-" + id}, want: "CardNotFoundError"},
		{name: "not_a_card", token: token, input: map[string]any{"id": notCardID, "revision": "1", "name": "ワイバーン-" + id}, want: "CardNotFoundError"},
		{name: "stale_revision", token: token, input: map[string]any{"id": renamed["id"], "revision": renamed["revision"], "name": "ハイポーション-" + id}, want: "RevisionConflictError"},
		{name: "name_in_use", token: token, input: map[string]any{"id": card["id"], "revision": card["revision"], "name": " " + other["name"].(string) + " "}, want: "CardNameAlreadyInUseError"},
		{name: "blank_name", token: token, input: map[string]any{"id": card["id"], "revision": card["revision"], "name": " "}, want: "ValidationErrors"},
		{name: "not_operator", token: notOperator, input: map[string]any{"id": card["id"], "revision": card["revision"], "name": "ワイバーン-" + id}, want: "ForbiddenError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := client.Post(t, tt.token, renameCardMutation, map[string]any{"input": tt.input})

			require.Equal(t, http.StatusOK, status)
			require.Nil(t, body["errors"])
			require.Equal(t, tt.want, body["data"].(map[string]any)["renameCard"].(map[string]any)["__typename"])
		})
	}
}
