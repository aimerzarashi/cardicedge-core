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

const presetDeckFields = `id name availability publication totalCount revision registeredAt updatedAt
	cards { count card { __typename id name } }`

const presetDeckQuery = `query ($id: UUID!) {
	presetDeck(id: $id) {
		__typename
		... on PresetDeck { ` + presetDeckFields + ` }
	}
}`

const presetDecksListQuery = `query ($filter: PresetDeckFilter, $first: Int, $after: String) {
	presetDecks(filter: $filter, first: $first, after: $after) {
		__typename
		... on PresetDeckConnection {
			edges { cursor node { ` + presetDeckFields + ` } }
			pageInfo { hasNextPage }
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const presetDeckErrorFields = `... on ValidationErrors { errors { __typename field ... on FieldOutOfRange { min max } ... on FieldTotalTooLarge { max } } }`

const registerPresetDeckMutation = `mutation ($input: RegisterPresetDeckInput!) {
	registerPresetDeck(input: $input) {
		__typename
		... on RegisterPresetDeckSuccess { id revision }
		` + presetDeckErrorFields + `
	}
}`

const renamePresetDeckMutation = `mutation ($input: RenamePresetDeckInput!) {
	renamePresetDeck(input: $input) {
		__typename
		... on RenamePresetDeckSuccess { id revision }
		` + presetDeckErrorFields + `
	}
}`

const setPresetDeckCardCountsMutation = `mutation ($input: SetPresetDeckCardCountsInput!) {
	setPresetDeckCardCounts(input: $input) {
		__typename
		... on SetPresetDeckCardCountsSuccess { id revision }
		` + presetDeckErrorFields + `
	}
}`

const deletePresetDeckMutation = `mutation ($input: DeletePresetDeckInput!) {
	deletePresetDeck(input: $input) {
		__typename
		... on DeletePresetDeckSuccess { id }
	}
}`

const changePresetDeckAvailabilityMutation = `mutation ($input: ChangePresetDeckAvailabilityInput!) {
	changePresetDeckAvailability(input: $input) {
		__typename
		... on ChangePresetDeckAvailabilitySuccess { id revision }
	}
}`

func presetDeckOperation(t *testing.T, token, mutation, field string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, mutation, map[string]any{"input": input}, field)
}

func registerPresetDeck(t *testing.T, token, name string) map[string]any {
	t.Helper()
	result := presetDeckOperation(t, token, registerPresetDeckMutation, "registerPresetDeck", map[string]any{"name": name})
	require.Equal(t, "RegisterPresetDeckSuccess", result["__typename"])
	return result
}

func presetDeckInput(presetDeck map[string]any, extra map[string]any) map[string]any {
	input := map[string]any{"id": presetDeck["id"], "revision": presetDeck["revision"]}
	for k, v := range extra {
		input[k] = v
	}
	return input
}

func renamePresetDeck(t *testing.T, token string, presetDeck map[string]any, name string) map[string]any {
	t.Helper()
	return presetDeckOperation(t, token, renamePresetDeckMutation, "renamePresetDeck", presetDeckInput(presetDeck, map[string]any{"name": name}))
}

func setPresetDeckCardCounts(t *testing.T, token string, presetDeck map[string]any, cards ...map[string]any) map[string]any {
	t.Helper()
	return presetDeckOperation(t, token, setPresetDeckCardCountsMutation, "setPresetDeckCardCounts", presetDeckInput(presetDeck, map[string]any{"cards": cards}))
}

func changePresetDeckAvailability(t *testing.T, token string, presetDeck map[string]any, availability string) map[string]any {
	t.Helper()
	return presetDeckOperation(t, token, changePresetDeckAvailabilityMutation, "changePresetDeckAvailability", presetDeckInput(presetDeck, map[string]any{"availability": availability}))
}

func deletePresetDeck(t *testing.T, token string, presetDeck map[string]any) map[string]any {
	t.Helper()
	return presetDeckOperation(t, token, deletePresetDeckMutation, "deletePresetDeck", presetDeckInput(presetDeck, nil))
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitPresetDeck(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var presetDeck map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		presetDeck, err = client.TryData(t.Context(), token, presetDeckQuery, map[string]any{"id": id}, "presetDeck")
		if assert.NoError(c, err) {
			assert.Equal(c, "PresetDeck", presetDeck["__typename"])
			assert.Equal(c, revision, presetDeck["revision"])
		}
	})
	return presetDeck
}

// 合計がちょうど 40 枚のプリセットデッキ（4 枚ずつ 10 種類のクリーチャー。未公開）を作り、{id, revision} と入れたカードの {id, revision} を返す
func fullPresetDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	presetDeck := registerPresetDeck(t, token, name)
	creatures, cards := fullCards(t, token, name)
	filled := setPresetDeckCardCounts(t, token, presetDeck, cards...)
	require.Equal(t, "SetPresetDeckCardCountsSuccess", filled["__typename"])
	return ref(filled), creatures
}

// 公開した、合計がちょうど 40 枚のプリセットデッキを作る
func publishedPresetDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	presetDeck, creatures := fullPresetDeck(t, token, name)
	return requirePublished(t, token, "PRESET_DECK", presetDeck), creatures
}

func TestRegisterPresetDeck_ListsUnpublishedPresetDeck(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)

	registered := registerPresetDeck(t, token, " 初心者-"+id+" ")

	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, presetDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "presetDecks")
		if assert.NoError(c, err) && assert.Len(c, connection["edges"], 1) {
			assert.Equal(c, registered["revision"], edgeNodes(connection)[0]["revision"])
		}
	})
	node := edgeNodes(connection)[0]
	require.Equal(t, registered["id"], node["id"])
	require.Equal(t, "初心者-"+id, node["name"])
	require.Equal(t, "AVAILABLE", node["availability"])
	require.Equal(t, "UNPUBLISHED", node["publication"])
	require.EqualValues(t, 0, node["totalCount"])
	require.Empty(t, node["cards"])
	require.Equal(t, node["registeredAt"], node["updatedAt"])
	detail := waitPresetDeck(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestPresetDecks_FiltersByPublicationAndAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerPresetDeck(t, token, "初心者-"+id)
	waitPresetDeck(t, token, registered["id"], registered["revision"])

	unpublished := client.Data(t, token, presetDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"UNPUBLISHED"}, "availabilities": []any{"AVAILABLE"}}}, "presetDecks")
	published := client.Data(t, token, presetDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"PUBLISHED", "CHANGED"}}}, "presetDecks")
	unavailable := client.Data(t, token, presetDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "availabilities": []any{"UNAVAILABLE"}}}, "presetDecks")
	empty := client.Data(t, token, presetDecksListQuery, map[string]any{"filter": map[string]any{"availabilities": []any{}, "publications": []any{}}}, "presetDecks")

	require.Len(t, unpublished["edges"], 1)
	require.Empty(t, published["edges"])
	require.Empty(t, unavailable["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.availabilities"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.publications"},
	}}, empty)
}

// 名前は公開・使用可否によらず、すべてのプリセットデッキの中で一意。削除すると使えるようになる
func TestPresetDeckName_IsUniqueAmongAllPresetDecksRegardlessOfStates(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedPresetDeck(t, token, "公開-"+id)
	unpublished := registerPresetDeck(t, token, "未公開-"+id)

	sameAsPublished := presetDeckOperation(t, token, registerPresetDeckMutation, "registerPresetDeck", map[string]any{"name": " 公開-" + id})
	renameToPublished := renamePresetDeck(t, token, unpublished, "公開-"+id)
	unavailable := changePresetDeckAvailability(t, token, published, "UNAVAILABLE")
	sameAsUnavailable := presetDeckOperation(t, token, registerPresetDeckMutation, "registerPresetDeck", map[string]any{"name": "公開-" + id})
	deleted := deletePresetDeck(t, token, unpublished)
	reused := presetDeckOperation(t, token, registerPresetDeckMutation, "registerPresetDeck", map[string]any{"name": "未公開-" + id})

	require.Equal(t, "PresetDeckNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "PresetDeckNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "ChangePresetDeckAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, "PresetDeckNameAlreadyInUseError", sameAsUnavailable["__typename"])
	require.Equal(t, "DeletePresetDeckSuccess", deleted["__typename"])
	require.Equal(t, "RegisterPresetDeckSuccess", reused["__typename"])
}

func TestSetPresetDeckCardCounts_ShowsCardsInCardListOrder(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	spellID := registerPublishedSpell(t, token, "ファイアボール-"+id)["id"]
	dragonID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	presetDeck := registerPresetDeck(t, token, "初心者-"+id)

	result := setPresetDeckCardCounts(t, token, presetDeck, cardCount(spellID, 1), cardCount(dragonID, 3))

	require.Equal(t, "SetPresetDeckCardCountsSuccess", result["__typename"])
	require.Equal(t, presetDeck["id"], result["id"])
	detail := waitPresetDeck(t, token, presetDeck["id"], result["revision"])
	require.Equal(t, []any{
		map[string]any{"count": float64(3), "card": map[string]any{"__typename": "Creature", "id": dragonID, "name": "ドラゴン-" + id}},
		map[string]any{"count": float64(1), "card": map[string]any{"__typename": "Spell", "id": spellID, "name": "ファイアボール-" + id}},
	}, detail["cards"])
	require.EqualValues(t, 4, detail["totalCount"])
}

// 誤りは位置を含む項目名で返し、どれか 1 つでも誤りがあれば何も変えない
func TestSetPresetDeckCardCounts_ReturnsFieldErrorPerCard(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	presetDeck := registerPresetDeck(t, token, "初心者-"+id)

	result := setPresetDeckCardCounts(t, token, presetDeck,
		cardCount(published, 2), cardCount(uuid.NewString(), 1), cardCount(published, 5))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldNotFound", "field": "cards.1.cardId"},
		map[string]any{"__typename": "FieldDuplicated", "field": "cards.2.cardId"},
		map[string]any{"__typename": "FieldOutOfRange", "field": "cards.2.count", "min": float64(0), "max": float64(4)},
	}}, result)
}

// 新しく入れるカードは使用可だけで、公開していなくてもよい（公開していないものは、デッキを公開するときに断る）
func TestSetPresetDeckCardCounts_AcceptsUnpublishedAndRejectsUnavailableNewCard(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	unpublishedCard := registerCreature(t, token, "未公開-"+id)["creature"].(map[string]any)
	unavailableCard := changeCardAvailability(t, token, registerCreature(t, token, "使用不可-"+id)["creature"].(map[string]any), "UNAVAILABLE")
	presetDeck := registerPresetDeck(t, token, "初心者-"+id)

	rejected := setPresetDeckCardCounts(t, token, presetDeck, cardCount(unpublishedCard["id"], 1), cardCount(unavailableCard["id"], 1))
	accepted := setPresetDeckCardCounts(t, token, presetDeck, cardCount(unpublishedCard["id"], 1))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldUnavailable", "field": "cards.1.cardId"},
	}}, rejected)
	require.Equal(t, "SetPresetDeckCardCountsSuccess", accepted["__typename"])
}

// 名前と枚数は公開した後も使用不可でも変えられ、変えた後に決まりの合計でなくてもよい（合計は次に公開するときに確かめる）
func TestPresetDeckEditing_IsAllowedWhenPublishedOrUnavailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, publishedCards := publishedPresetDeck(t, token, "公開-"+id)
	unavailable, unavailableCards := publishedPresetDeck(t, token, "使用不可-"+id)
	unavailable = ref(changePresetDeckAvailability(t, token, unavailable, "UNAVAILABLE"))
	replacement := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	tests := []struct {
		name       string
		presetDeck map[string]any
		cards      []map[string]any
		wantTotal  int
	}{
		// 1 種類目の 4 枚を外して別のカードを 1 枚入れ、合計を 37 枚にする
		{name: "published", presetDeck: published, cards: []map[string]any{cardCount(publishedCards[0]["id"], 0), cardCount(replacement, 1)}, wantTotal: 37},
		{name: "unavailable", presetDeck: unavailable, cards: []map[string]any{cardCount(unavailableCards[0]["id"], 3)}, wantTotal: 39},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renamePresetDeck(t, token, tt.presetDeck, "別名-"+tt.name[:3]+"-"+id)
			require.Equal(t, "RenamePresetDeckSuccess", renamed["__typename"])

			changed := setPresetDeckCardCounts(t, token, ref(renamed), tt.cards...)

			require.Equal(t, "SetPresetDeckCardCountsSuccess", changed["__typename"])
			changedDetail := waitPresetDeck(t, token, tt.presetDeck["id"], changed["revision"])
			require.Equal(t, "別名-"+tt.name[:3]+"-"+id, changedDetail["name"])
			require.Equal(t, "CHANGED", changedDetail["publication"])
			require.EqualValues(t, tt.wantTotal, changedDetail["totalCount"])
		})
	}
}

// 公開したことがあるものは、使用不可にしても消せない（スターターセットから使われうるため）
func TestDeletePresetDeck_IsRejectedOncePublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedPresetDeck(t, token, "公開-"+id)

	whenPublished := deletePresetDeck(t, token, published)
	unavailable := changePresetDeckAvailability(t, token, published, "UNAVAILABLE")
	whenUnavailable := deletePresetDeck(t, token, ref(unavailable))

	require.Equal(t, "PresetDeckAlreadyPublishedError", whenPublished["__typename"])
	require.Equal(t, "PresetDeckAlreadyPublishedError", whenUnavailable["__typename"])
}

// 使用可なら、満たしていない条件を、カードの名前を添えてすべて返す。使用不可なら確かめずに公開できる
func TestPublishPresetDeck_RefusesUnmetConditionsOnlyWhenAvailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	presetDeck := registerPresetDeck(t, token, "少ない-"+id)
	filled := setPresetDeckCardCounts(t, token, presetDeck, cardCount(card["id"], 3))
	require.Equal(t, "ChangeCardAvailabilitySuccess", changeCardAvailability(t, token, card, "UNAVAILABLE")["__typename"])

	refused := publishMaster(t, token, "PRESET_DECK", filled)
	unavailable := changePresetDeckAvailability(t, token, ref(filled), "UNAVAILABLE")
	published := publishMaster(t, token, "PRESET_DECK", unavailable)

	references := []any{map[string]any{"kind": "CARD", "id": card["id"], "name": "ドラゴン-" + id}}
	require.Equal(t, map[string]any{"__typename": "MasterPublishRefused", "problems": []any{
		map[string]any{"__typename": "DeckTotalCardCountMismatchedProblem", "totalCount": float64(3), "requiredCount": float64(40)},
		map[string]any{"__typename": "ReferencesUnavailableProblem", "references": references},
		map[string]any{"__typename": "ReferencesUnpublishedProblem", "references": references},
	}}, refused)
	require.Equal(t, "MasterPublished", published["__typename"])
}

// 公開は中身が同じでも何度でもでき、使用可否の同じ値への変更は revision を進めない
func TestPublishPresetDeck_CanBeRepeatedAndShowsChangedUntilRepublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published, _ := publishedPresetDeck(t, token, "初心者-"+testhelper.UniqueID(t))

	again := requirePublished(t, token, "PRESET_DECK", published)
	againDetail := waitPresetDeck(t, token, published["id"], again["revision"])
	unavailable := changePresetDeckAvailability(t, token, again, "UNAVAILABLE")
	same := changePresetDeckAvailability(t, token, ref(unavailable), "UNAVAILABLE")
	unavailableDetail := waitPresetDeck(t, token, published["id"], unavailable["revision"])
	republished := requirePublished(t, token, "PRESET_DECK", unavailable)
	republishedDetail := waitPresetDeck(t, token, published["id"], republished["revision"])

	require.NotEqual(t, published["revision"], again["revision"])
	require.Equal(t, "PUBLISHED", againDetail["publication"])
	require.Equal(t, "ChangePresetDeckAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, unavailable, same)
	require.Equal(t, "UNAVAILABLE", unavailableDetail["availability"])
	require.Equal(t, "CHANGED", unavailableDetail["publication"])
	require.Equal(t, "UNAVAILABLE", republishedDetail["availability"])
	require.Equal(t, "PUBLISHED", republishedDetail["publication"])
}

// 比べるのは操作の revision のタグだけ。枚数の変更は枚数と削除の操作の、使用可否の変更は使用可否と削除の操作の revision を古くする
func TestPresetDeckMutations_ReturnRevisionConflictWhenPresetDeckChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	countsChanged := registerPresetDeck(t, token, "枚数-"+id)
	require.Equal(t, "SetPresetDeckCardCountsSuccess", setPresetDeckCardCounts(t, token, countsChanged, cardCount(cardID, 1))["__typename"])
	availabilityChanged := registerPresetDeck(t, token, "使用可否-"+id)
	require.Equal(t, "ChangePresetDeckAvailabilitySuccess", changePresetDeckAvailability(t, token, availabilityChanged, "UNAVAILABLE")["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "set_card_counts_after_counts", stale: countsChanged, mutation: setPresetDeckCardCountsMutation, field: "setPresetDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 2)}}},
		{name: "delete_after_counts", stale: countsChanged, mutation: deletePresetDeckMutation, field: "deletePresetDeck"},
		{name: "change_availability_after_availability", stale: availabilityChanged, mutation: changePresetDeckAvailabilityMutation, field: "changePresetDeckAvailability", extra: map[string]any{"availability": "AVAILABLE"}},
		{name: "delete_after_availability", stale: availabilityChanged, mutation: deletePresetDeckMutation, field: "deletePresetDeck"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := presetDeckOperation(t, token, tt.mutation, tt.field, presetDeckInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 使用可否の操作は枚数を読まないので、枚数の変更で revision を古くしない。公開は今の姿をまるごと出すので断る
func TestPresetDeckMutations_CountsChangeStalesPublishButNotAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	// 公開の条件の誤りが先に返らないよう、枚数を変えた後も条件を満たす形にする
	published, _ := publishedPresetDeck(t, token, "初心者-"+id)
	_, replacement := fullCards(t, token, "入れ替え-"+id)
	removed := waitPresetDeck(t, token, published["id"], published["revision"])["cards"].([]any)
	for _, card := range removed {
		replacement = append(replacement, cardCount(card.(map[string]any)["card"].(map[string]any)["id"], 0))
	}

	counted := setPresetDeckCardCounts(t, token, published, replacement...)
	availability := changePresetDeckAvailability(t, token, published, "AVAILABLE")
	stale := publishMaster(t, token, "PRESET_DECK", published)

	require.Equal(t, "SetPresetDeckCardCountsSuccess", counted["__typename"])
	require.Equal(t, "ChangePresetDeckAvailabilitySuccess", availability["__typename"])
	require.Equal(t, "RevisionConflictError", stale["__typename"])
}

// 名前の変更は、名前を変える操作と削除の revision を古くする
func TestPresetDeckMutations_ReturnRevisionConflictWhenNameChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	stale := registerPresetDeck(t, token, "初心者-"+id)
	require.Equal(t, "RenamePresetDeckSuccess", renamePresetDeck(t, token, stale, "中級者-"+id)["__typename"])
	tests := []struct {
		name     string
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "rename", mutation: renamePresetDeckMutation, field: "renamePresetDeck", extra: map[string]any{"name": "上級者-" + id}},
		{name: "delete", mutation: deletePresetDeckMutation, field: "deletePresetDeck"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := presetDeckOperation(t, token, tt.mutation, tt.field, presetDeckInput(stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前を変えても、名前を変える前に見た revision で枚数を変えられる（枚数の操作は名前を読まないため）
func TestRenamePresetDeck_DoesNotMakeTheRevisionStaleForCardCounts(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	presetDeck := registerPresetDeck(t, token, "初心者-"+id)
	require.Equal(t, "RenamePresetDeckSuccess", renamePresetDeck(t, token, presetDeck, "中級者-"+id)["__typename"])

	changed := setPresetDeckCardCounts(t, token, presetDeck, cardCount(cardID, 1))

	require.Equal(t, "SetPresetDeckCardCountsSuccess", changed["__typename"])
}

func TestDeletePresetDeck_RemovesUnpublishedPresetDeck(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	presetDeck := registerPresetDeck(t, token, "初心者-"+testhelper.UniqueID(t))
	waitPresetDeck(t, token, presetDeck["id"], presetDeck["revision"])

	result := deletePresetDeck(t, token, presetDeck)

	require.Equal(t, map[string]any{"__typename": "DeletePresetDeckSuccess", "id": presetDeck["id"]}, result)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		found, err := client.TryData(t.Context(), token, presetDeckQuery, map[string]any{"id": presetDeck["id"]}, "presetDeck")
		if assert.NoError(c, err) {
			assert.Equal(c, "PresetDeckNotFoundError", found["__typename"])
		}
	})
}

// 削除したプリセットデッキへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す
func TestPresetDeckMutations_ReturnDeletedErrorAfterDeletion(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	presetDeck := registerPresetDeck(t, token, "初心者-"+id)
	require.Equal(t, "DeletePresetDeckSuccess", deletePresetDeck(t, token, presetDeck)["__typename"])

	renamed := renamePresetDeck(t, token, presetDeck, "中級者-"+id)
	published := publishMaster(t, token, "PRESET_DECK", presetDeck)

	require.Equal(t, "PresetDeckDeletedError", renamed["__typename"])
	require.Equal(t, "MasterNotFoundError", published["__typename"])
}

func TestPresetDeckOperations_ReturnResultTypeWhenNotFoundOrNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}
	withExtra := func(extra map[string]any) map[string]any {
		return presetDeckInput(unknown, extra)
	}
	tests := []struct {
		name      string
		token     string
		operation string
		field     string
		variables map[string]any
		want      string
	}{
		{name: "detail_of_unknown", token: operators.Token(t), operation: presetDeckQuery, field: "presetDeck",
			variables: map[string]any{"id": uuid.NewString()}, want: "PresetDeckNotFoundError"},
		{name: "rename_unknown", token: operators.Token(t), operation: renamePresetDeckMutation, field: "renamePresetDeck",
			variables: map[string]any{"input": withExtra(map[string]any{"name": "初心者-" + testhelper.UniqueID(t)})}, want: "PresetDeckNotFoundError"},
		{name: "set_card_counts_unknown", token: operators.Token(t), operation: setPresetDeckCardCountsMutation, field: "setPresetDeckCardCounts",
			variables: map[string]any{"input": withExtra(map[string]any{"cards": []any{}})}, want: "PresetDeckNotFoundError"},
		{name: "delete_unknown", token: operators.Token(t), operation: deletePresetDeckMutation, field: "deletePresetDeck",
			variables: map[string]any{"input": unknown}, want: "PresetDeckNotFoundError"},
		{name: "change_availability_unknown", token: operators.Token(t), operation: changePresetDeckAvailabilityMutation, field: "changePresetDeckAvailability",
			variables: map[string]any{"input": withExtra(map[string]any{"availability": "AVAILABLE"})}, want: "PresetDeckNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: presetDecksListQuery, field: "presetDecks",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerPresetDeckMutation, field: "registerPresetDeck",
			variables: map[string]any{"input": map[string]any{"name": "初心者-" + testhelper.UniqueID(t)}}, want: "ForbiddenError"},
		{name: "change_availability_by_not_operator", token: notOperator, operation: changePresetDeckAvailabilityMutation, field: "changePresetDeckAvailability",
			variables: map[string]any{"input": withExtra(map[string]any{"availability": "AVAILABLE"})}, want: "ForbiddenError"},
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
