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

// 投影されるまで待ち、どの種類のカードも、操作の結果の revision と、渡した使用可否・公開の状態になったことを確かめる
func waitCardStates(t *testing.T, token string, cards map[string]map[string]any, availability, publication string) {
	t.Helper()
	testhelper.Eventually(t, func(c *assert.CollectT) {
		for _, card := range cards {
			got, err := client.TryData(t.Context(), token, cardQuery, map[string]any{"id": card["id"]}, "card")
			if assert.NoError(c, err) {
				assert.Equal(c, card["revision"], got["revision"])
				assert.Equal(c, availability, got["availability"])
				assert.Equal(c, publication, got["publication"])
			}
		}
	})
}

// 使用可否と公開は互いに変えない。使用可否を変えると、公開し直すまで変更ありになる
func TestCardPublication_MovesIndependentlyOfAvailabilityForAnyKind(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	cards := registerEachKind(t, token, testhelper.UniqueID(t))
	// 効果の無いスペルは公開できないので、公開の前に効果を入れる
	cards["spell"] = changeSpellEffect(t, token, cards["spell"]["id"], cards["spell"]["revision"], map[string]any{"drawCards": map[string]any{"count": 1}})

	for kind, card := range cards {
		cards[kind] = requirePublished(t, token, "CARD", card)
	}
	waitCardStates(t, token, cards, "AVAILABLE", "PUBLISHED")
	for kind, card := range cards {
		cards[kind] = changeCardAvailability(t, token, card, "UNAVAILABLE")
		require.Equal(t, "ChangeCardAvailabilitySuccess", cards[kind]["__typename"])
	}
	waitCardStates(t, token, cards, "UNAVAILABLE", "CHANGED")
	for kind, card := range cards {
		cards[kind] = requirePublished(t, token, "CARD", card)
	}
	waitCardStates(t, token, cards, "UNAVAILABLE", "PUBLISHED")
}

// 変わらない操作は成功し、revision を進めない
func TestChangeCardAvailability_KeepsRevisionWhenUnchanged(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	card := registerCreature(t, token, "ドラゴン-"+testhelper.UniqueID(t))["creature"].(map[string]any)

	same := changeCardAvailability(t, token, card, "AVAILABLE")

	require.Equal(t, map[string]any{"__typename": "ChangeCardAvailabilitySuccess", "id": card["id"], "revision": card["revision"]}, same)
}

func TestChangeCardAvailability_ReturnsResultTypePerReason(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	stale := registerItem(t, token, "ポーション-"+id)["item"].(map[string]any)
	require.Equal(t, "ChangeCardAvailabilitySuccess", changeCardAvailability(t, token, stale, "UNAVAILABLE")["__typename"])
	tests := []struct {
		name  string
		token string
		card  map[string]any
		want  string
	}{
		{name: "unknown_card", token: token, card: map[string]any{"id": uuid.NewString(), "revision": "1"}, want: "CardNotFoundError"},
		{name: "not_a_card", token: token, card: map[string]any{"id": registerNonCardID(t, token), "revision": "1"}, want: "CardNotFoundError"},
		{name: "stale_revision", token: token, card: stale, want: "RevisionConflictError"},
		{name: "not_operator", token: key.Sign(t, idptest.ValidClaims("not-operator")), card: card, want: "ForbiddenError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := map[string]any{"id": tt.card["id"], "revision": tt.card["revision"], "availability": "AVAILABLE"}
			status, body := client.Post(t, tt.token, changeCardAvailabilityMutation, map[string]any{"input": input})

			require.Equal(t, http.StatusOK, status)
			require.Nil(t, body["errors"])
			require.Equal(t, tt.want, body["data"].(map[string]any)["changeCardAvailability"].(map[string]any)["__typename"])
		})
	}
}

// 使用可否と公開の絞り込みは、指定が無ければすべて、両方を指定すれば両方に合うものだけ
func TestCards_FiltersByAvailabilitiesAndPublicationsOnlyWhenGiven(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registerCreature(t, token, "未公開-"+id)
	registerPublishedCreature(t, token, "公開-"+id)
	changed := changeCardAvailability(t, token, registerPublishedCreature(t, token, "使用不可-"+id), "UNAVAILABLE")
	testhelper.Eventually(t, func(c *assert.CollectT) {
		got, err := client.TryData(t.Context(), token, cardQuery, map[string]any{"id": changed["id"]}, "card")
		if assert.NoError(c, err) {
			assert.Equal(c, changed["revision"], got["revision"])
		}
	})
	testhelper.Eventually(t, func(c *assert.CollectT) {
		connection, err := client.TryData(t.Context(), token, cardsQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []string{"PUBLISHED"}}}, "cards")
		if assert.NoError(c, err) {
			assert.Equal(c, []string{"公開-" + id}, cardNames(connection))
		}
	})
	waitCards(t, token, id, 3)
	tests := []struct {
		name   string
		filter map[string]any
		want   []string
	}{
		{name: "unpublished", filter: map[string]any{"publications": []string{"UNPUBLISHED"}}, want: []string{"未公開-" + id}},
		{name: "unpublished_or_changed", filter: map[string]any{"publications": []string{"UNPUBLISHED", "CHANGED"}}, want: []string{"使用不可-" + id, "未公開-" + id}},
		{name: "unavailable", filter: map[string]any{"availabilities": []string{"UNAVAILABLE"}}, want: []string{"使用不可-" + id}},
		{name: "available_and_changed", filter: map[string]any{"availabilities": []string{"AVAILABLE"}, "publications": []string{"CHANGED"}}, want: []string{}},
		{name: "not_given", filter: map[string]any{}, want: []string{"使用不可-" + id, "公開-" + id, "未公開-" + id}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.filter["nameContains"] = id

			require.ElementsMatch(t, tt.want, cardNames(listCards(t, token, map[string]any{"filter": tt.filter})))
		})
	}
}
