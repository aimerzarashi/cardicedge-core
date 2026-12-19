package studio_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const publishCandidatesQuery = `query ($filter: PublishCandidateFilter) {
	publishCandidates(filter: $filter) {
		__typename
		... on ValidationErrors { errors { __typename field } }
		... on PublishCandidates { candidates { kind id name availability publication revision } }
	}
}`

// 結合テストは DB を共有するので、候補を渡した ID のものだけに絞る
func candidatesOf(result map[string]any, ids ...any) []any {
	found := []any{}
	for _, candidate := range result["candidates"].([]any) {
		for _, id := range ids {
			if candidate.(map[string]any)["id"] == id {
				found = append(found, candidate)
			}
		}
	}
	return found
}

// 新しいカードとそれを使うデッキを、並びによらず 1 回で公開できる。公開したものは候補から外れる
func TestPublishMasters_PublishesNewCardsAndTheirDeckTogether(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	ids := []any{}
	cards := []map[string]any{}
	requests := []map[string]any{}
	for _, name := range []string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"} {
		card := registerCreature(t, token, name+"-"+id)["creature"].(map[string]any)
		ids = append(ids, card["id"])
		cards = append(cards, cardCount(card["id"], 4))
		requests = append(requests, publishRequest("CARD", card))
	}
	presetDeck := setPresetDeckCardCounts(t, token, registerPresetDeck(t, token, "デッキ-"+id), cards...)
	ids = append(ids, presetDeck["id"])
	requests = append([]map[string]any{publishRequest("PRESET_DECK", presetDeck)}, requests...)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		before, err := client.TryData(t.Context(), token, publishCandidatesQuery, nil, "publishCandidates")
		if assert.NoError(c, err) {
			assert.Len(c, candidatesOf(before, ids...), 11)
		}
	})

	results := publishMasters(t, token, requests...)

	require.Len(t, results, 11)
	for _, result := range results {
		require.Equal(t, "MasterPublished", result["outcome"].(map[string]any)["__typename"])
	}
	require.Equal(t, presetDeck["id"], results[10]["id"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		after, err := client.TryData(t.Context(), token, publishCandidatesQuery, nil, "publishCandidates")
		if assert.NoError(c, err) {
			assert.Empty(c, candidatesOf(after, ids...))
		}
	})
}

// 断ったもの・古いもの・無いものがあっても、ほかは公開する。公開できなかったものは候補に残る
func TestPublishMasters_PublishesTheRestWhenSomeFail(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcMindsetUniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	spell := registerSpell(t, token, "ファイアボール-"+id)["spell"].(map[string]any)
	stale := registerNpcMindset(t, token, "古い-"+id)
	renamed := renameNpcMindset(t, token, stale, "新しい-"+id)
	require.Equal(t, "RenameNpcMindsetSuccess", renamed["__typename"])
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}

	results := publishMasters(t, token,
		publishRequest("BOARD", unknown),
		publishRequest("NPC_MINDSET", stale),
		publishRequest("CARD", spell),
		publishRequest("CARD", card),
	)

	outcomes := map[any]any{}
	for _, result := range results {
		outcomes[result["id"]] = result["outcome"].(map[string]any)["__typename"]
	}
	require.Equal(t, map[any]any{
		unknown["id"]: "MasterNotFoundError",
		stale["id"]:   "RevisionConflictError",
		spell["id"]:   "MasterPublishRefused",
		card["id"]:    "MasterPublished",
	}, outcomes)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		after, err := client.TryData(t.Context(), token, publishCandidatesQuery, nil, "publishCandidates")
		if assert.NoError(c, err) {
			assert.Equal(c, []any{
				map[string]any{"kind": "CARD", "id": spell["id"], "name": "ファイアボール-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED", "revision": spell["revision"]},
				map[string]any{"kind": "NPC_MINDSET", "id": stale["id"], "name": "新しい-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED", "revision": renamed["revision"]},
			}, candidatesOf(after, card["id"], spell["id"], stale["id"]))
		}
	})
}

func TestPublishMasters_ReturnsFieldErrorsForEmptyAndDuplicatedInput(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)
	request := publishRequest("CARD", card)
	tests := []struct {
		name    string
		masters []any
		want    map[string]any
	}{
		{name: "empty", masters: []any{}, want: map[string]any{"__typename": "FieldRequired", "field": "masters"}},
		{name: "duplicated", masters: []any{request, request}, want: map[string]any{"__typename": "FieldDuplicated", "field": "masters.1.id"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := client.Data(t, token, publishMastersMutation, map[string]any{"input": map[string]any{"masters": tt.masters}}, "publishMasters")

			require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{tt.want}}, result)
		})
	}
}

func TestPublishCandidates_FiltersByKindAndName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registerCreature(t, token, "ドラゴン-"+id)
	presetDeck := registerPresetDeck(t, token, "デッキ-"+id)
	filter := map[string]any{"filter": map[string]any{"nameContains": id, "kinds": []any{"PRESET_DECK", "BOARD"}}}

	testhelper.Eventually(t, func(c *assert.CollectT) {
		result, err := client.TryData(t.Context(), token, publishCandidatesQuery, filter, "publishCandidates")
		if assert.NoError(c, err) {
			assert.Equal(c, []any{
				map[string]any{"kind": "PRESET_DECK", "id": presetDeck["id"], "name": "デッキ-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED", "revision": presetDeck["revision"]},
			}, result["candidates"])
		}
	})
}

func TestPublishCandidates_ReturnsPublishedOnlyWhenRequested(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerPublishedCreature(t, token, "ドラゴン-"+id)
	published := map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"PUBLISHED"}}}

	testhelper.Eventually(t, func(c *assert.CollectT) {
		result, err := client.TryData(t.Context(), token, publishCandidatesQuery, published, "publishCandidates")
		if assert.NoError(c, err) {
			assert.Equal(c, []any{
				map[string]any{"kind": "CARD", "id": card["id"], "name": "ドラゴン-" + id, "availability": "AVAILABLE", "publication": "PUBLISHED", "revision": card["revision"]},
			}, result["candidates"])
		}
	})
	result := client.Data(t, token, publishCandidatesQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "publishCandidates")
	require.Empty(t, result["candidates"])
}

func TestPublishCandidates_ReturnsFieldErrorsForBlankNameAndEmptyLists(t *testing.T) {
	t.Parallel()
	filter := map[string]any{"filter": map[string]any{"nameContains": " ", "kinds": []any{}, "publications": []any{}}}

	result := client.Data(t, operators.Token(t), publishCandidatesQuery, filter, "publishCandidates")

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.nameContains"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.kinds"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.publications"},
	}}, result)
}

func TestPublication_ReturnsForbiddenErrorWhenNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	request := publishRequest("CARD", map[string]any{"id": uuid.NewString(), "revision": "1"})

	candidates := client.Data(t, notOperator, publishCandidatesQuery, nil, "publishCandidates")
	published := client.Data(t, notOperator, publishMastersMutation, map[string]any{"input": map[string]any{"masters": []any{request}}}, "publishMasters")

	require.Equal(t, "ForbiddenError", candidates["__typename"])
	require.Equal(t, "ForbiddenError", published["__typename"])
}
