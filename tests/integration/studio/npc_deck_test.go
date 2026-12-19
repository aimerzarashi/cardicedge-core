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

const npcDeckFields = `id name availability publication totalCount revision registeredAt updatedAt
	cards { count card { __typename id name } }`

const npcDeckQuery = `query ($id: UUID!) {
	npcDeck(id: $id) {
		__typename
		... on NpcDeck { ` + npcDeckFields + ` }
	}
}`

const npcDecksListQuery = `query ($filter: NpcDeckFilter, $first: Int, $after: String) {
	npcDecks(filter: $filter, first: $first, after: $after) {
		__typename
		... on NpcDeckConnection {
			edges { cursor node { ` + npcDeckFields + ` } }
			pageInfo { hasNextPage }
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const npcDeckErrorFields = `... on ValidationErrors { errors { __typename field ... on FieldOutOfRange { min max } ... on FieldTotalTooLarge { max } } }`

const registerNpcDeckMutation = `mutation ($input: RegisterNpcDeckInput!) {
	registerNpcDeck(input: $input) {
		__typename
		... on RegisterNpcDeckSuccess { id revision }
		` + npcDeckErrorFields + `
	}
}`

const renameNpcDeckMutation = `mutation ($input: RenameNpcDeckInput!) {
	renameNpcDeck(input: $input) {
		__typename
		... on RenameNpcDeckSuccess { id revision }
		` + npcDeckErrorFields + `
	}
}`

const setNpcDeckCardCountsMutation = `mutation ($input: SetNpcDeckCardCountsInput!) {
	setNpcDeckCardCounts(input: $input) {
		__typename
		... on SetNpcDeckCardCountsSuccess { id revision }
		` + npcDeckErrorFields + `
	}
}`

const deleteNpcDeckMutation = `mutation ($input: DeleteNpcDeckInput!) {
	deleteNpcDeck(input: $input) {
		__typename
		... on DeleteNpcDeckSuccess { id }
	}
}`

const changeNpcDeckAvailabilityMutation = `mutation ($input: ChangeNpcDeckAvailabilityInput!) {
	changeNpcDeckAvailability(input: $input) {
		__typename
		... on ChangeNpcDeckAvailabilitySuccess { id revision }
	}
}`

func npcDeckOperation(t *testing.T, token, mutation, field string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, mutation, map[string]any{"input": input}, field)
}

func registerNpcDeck(t *testing.T, token, name string) map[string]any {
	t.Helper()
	result := npcDeckOperation(t, token, registerNpcDeckMutation, "registerNpcDeck", map[string]any{"name": name})
	require.Equal(t, "RegisterNpcDeckSuccess", result["__typename"])
	return result
}

func npcDeckInput(npcDeck map[string]any, extra map[string]any) map[string]any {
	input := map[string]any{"id": npcDeck["id"], "revision": npcDeck["revision"]}
	for k, v := range extra {
		input[k] = v
	}
	return input
}

func renameNpcDeck(t *testing.T, token string, npcDeck map[string]any, name string) map[string]any {
	t.Helper()
	return npcDeckOperation(t, token, renameNpcDeckMutation, "renameNpcDeck", npcDeckInput(npcDeck, map[string]any{"name": name}))
}

func setNpcDeckCardCounts(t *testing.T, token string, npcDeck map[string]any, cards ...map[string]any) map[string]any {
	t.Helper()
	return npcDeckOperation(t, token, setNpcDeckCardCountsMutation, "setNpcDeckCardCounts", npcDeckInput(npcDeck, map[string]any{"cards": cards}))
}

func changeNpcDeckAvailability(t *testing.T, token string, npcDeck map[string]any, availability string) map[string]any {
	t.Helper()
	return npcDeckOperation(t, token, changeNpcDeckAvailabilityMutation, "changeNpcDeckAvailability", npcDeckInput(npcDeck, map[string]any{"availability": availability}))
}

func deleteNpcDeck(t *testing.T, token string, npcDeck map[string]any) map[string]any {
	t.Helper()
	return npcDeckOperation(t, token, deleteNpcDeckMutation, "deleteNpcDeck", npcDeckInput(npcDeck, nil))
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitNpcDeck(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var npcDeck map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		npcDeck, err = client.TryData(t.Context(), token, npcDeckQuery, map[string]any{"id": id}, "npcDeck")
		if assert.NoError(c, err) {
			assert.Equal(c, "NpcDeck", npcDeck["__typename"])
			assert.Equal(c, revision, npcDeck["revision"])
		}
	})
	return npcDeck
}

// 合計がちょうど 40 枚の NPC のデッキ（4 枚ずつ 10 種類のクリーチャー。未公開）を作り、{id, revision} と入れたカードの {id, revision} を返す
func fullNpcDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	npcDeck := registerNpcDeck(t, token, name)
	creatures, cards := fullCards(t, token, name)
	filled := setNpcDeckCardCounts(t, token, npcDeck, cards...)
	require.Equal(t, "SetNpcDeckCardCountsSuccess", filled["__typename"])
	return ref(filled), creatures
}

// 公開した、合計がちょうど 40 枚の NPC のデッキを作る
func publishedNpcDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	npcDeck, creatures := fullNpcDeck(t, token, name)
	return requirePublished(t, token, "NPC_DECK", npcDeck), creatures
}

func TestRegisterNpcDeck_ListsUnpublishedNpcDeck(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)

	registered := registerNpcDeck(t, token, " 初心者-"+id+" ")

	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, npcDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "npcDecks")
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
	detail := waitNpcDeck(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestNpcDecks_FiltersByPublicationAndAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerNpcDeck(t, token, "初心者-"+id)
	waitNpcDeck(t, token, registered["id"], registered["revision"])

	unpublished := client.Data(t, token, npcDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"UNPUBLISHED"}, "availabilities": []any{"AVAILABLE"}}}, "npcDecks")
	published := client.Data(t, token, npcDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"PUBLISHED", "CHANGED"}}}, "npcDecks")
	unavailable := client.Data(t, token, npcDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "availabilities": []any{"UNAVAILABLE"}}}, "npcDecks")
	empty := client.Data(t, token, npcDecksListQuery, map[string]any{"filter": map[string]any{"availabilities": []any{}, "publications": []any{}}}, "npcDecks")

	require.Len(t, unpublished["edges"], 1)
	require.Empty(t, published["edges"])
	require.Empty(t, unavailable["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.availabilities"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.publications"},
	}}, empty)
}

// 名前は公開・使用可否によらず、すべての NPC のデッキの中で一意。削除すると使えるようになる
func TestNpcDeckName_IsUniqueAmongAllNpcDecksRegardlessOfStates(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedNpcDeck(t, token, "公開-"+id)
	unpublished := registerNpcDeck(t, token, "未公開-"+id)

	sameAsPublished := npcDeckOperation(t, token, registerNpcDeckMutation, "registerNpcDeck", map[string]any{"name": " 公開-" + id})
	renameToPublished := renameNpcDeck(t, token, unpublished, "公開-"+id)
	unavailable := changeNpcDeckAvailability(t, token, published, "UNAVAILABLE")
	sameAsUnavailable := npcDeckOperation(t, token, registerNpcDeckMutation, "registerNpcDeck", map[string]any{"name": "公開-" + id})
	deleted := deleteNpcDeck(t, token, unpublished)
	reused := npcDeckOperation(t, token, registerNpcDeckMutation, "registerNpcDeck", map[string]any{"name": "未公開-" + id})

	require.Equal(t, "NpcDeckNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "NpcDeckNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "ChangeNpcDeckAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, "NpcDeckNameAlreadyInUseError", sameAsUnavailable["__typename"])
	require.Equal(t, "DeleteNpcDeckSuccess", deleted["__typename"])
	require.Equal(t, "RegisterNpcDeckSuccess", reused["__typename"])
}

func TestSetNpcDeckCardCounts_ShowsCardsInCardListOrder(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	spellID := registerPublishedSpell(t, token, "ファイアボール-"+id)["id"]
	dragonID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	npcDeck := registerNpcDeck(t, token, "初心者-"+id)

	result := setNpcDeckCardCounts(t, token, npcDeck, cardCount(spellID, 1), cardCount(dragonID, 3))

	require.Equal(t, "SetNpcDeckCardCountsSuccess", result["__typename"])
	require.Equal(t, npcDeck["id"], result["id"])
	detail := waitNpcDeck(t, token, npcDeck["id"], result["revision"])
	require.Equal(t, []any{
		map[string]any{"count": float64(3), "card": map[string]any{"__typename": "Creature", "id": dragonID, "name": "ドラゴン-" + id}},
		map[string]any{"count": float64(1), "card": map[string]any{"__typename": "Spell", "id": spellID, "name": "ファイアボール-" + id}},
	}, detail["cards"])
	require.EqualValues(t, 4, detail["totalCount"])
}

// 誤りは位置を含む項目名で返し、どれか 1 つでも誤りがあれば何も変えない
func TestSetNpcDeckCardCounts_ReturnsFieldErrorPerCard(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	npcDeck := registerNpcDeck(t, token, "初心者-"+id)

	result := setNpcDeckCardCounts(t, token, npcDeck,
		cardCount(published, 2), cardCount(uuid.NewString(), 1), cardCount(published, 5))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldNotFound", "field": "cards.1.cardId"},
		map[string]any{"__typename": "FieldDuplicated", "field": "cards.2.cardId"},
		map[string]any{"__typename": "FieldOutOfRange", "field": "cards.2.count", "min": float64(0), "max": float64(4)},
	}}, result)
}

// 新しく入れるカードは使用可だけで、公開していなくてもよい（公開していないものは、デッキを公開するときに断る）
func TestSetNpcDeckCardCounts_AcceptsUnpublishedAndRejectsUnavailableNewCard(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	unpublishedCard := registerCreature(t, token, "未公開-"+id)["creature"].(map[string]any)
	unavailableCard := changeCardAvailability(t, token, registerCreature(t, token, "使用不可-"+id)["creature"].(map[string]any), "UNAVAILABLE")
	npcDeck := registerNpcDeck(t, token, "初心者-"+id)

	rejected := setNpcDeckCardCounts(t, token, npcDeck, cardCount(unpublishedCard["id"], 1), cardCount(unavailableCard["id"], 1))
	accepted := setNpcDeckCardCounts(t, token, npcDeck, cardCount(unpublishedCard["id"], 1))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldUnavailable", "field": "cards.1.cardId"},
	}}, rejected)
	require.Equal(t, "SetNpcDeckCardCountsSuccess", accepted["__typename"])
}

// 名前と枚数は公開した後も使用不可でも変えられ、変えた後に決まりの合計でなくてもよい（合計は次に公開するときに確かめる）
func TestNpcDeckEditing_IsAllowedWhenPublishedOrUnavailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, publishedCards := publishedNpcDeck(t, token, "公開-"+id)
	unavailable, unavailableCards := publishedNpcDeck(t, token, "使用不可-"+id)
	unavailable = ref(changeNpcDeckAvailability(t, token, unavailable, "UNAVAILABLE"))
	replacement := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	tests := []struct {
		name      string
		npcDeck   map[string]any
		cards     []map[string]any
		wantTotal int
	}{
		// 1 種類目の 4 枚を外して別のカードを 1 枚入れ、合計を 37 枚にする
		{name: "published", npcDeck: published, cards: []map[string]any{cardCount(publishedCards[0]["id"], 0), cardCount(replacement, 1)}, wantTotal: 37},
		{name: "unavailable", npcDeck: unavailable, cards: []map[string]any{cardCount(unavailableCards[0]["id"], 3)}, wantTotal: 39},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renameNpcDeck(t, token, tt.npcDeck, "別名-"+tt.name[:3]+"-"+id)
			require.Equal(t, "RenameNpcDeckSuccess", renamed["__typename"])

			changed := setNpcDeckCardCounts(t, token, ref(renamed), tt.cards...)

			require.Equal(t, "SetNpcDeckCardCountsSuccess", changed["__typename"])
			changedDetail := waitNpcDeck(t, token, tt.npcDeck["id"], changed["revision"])
			require.Equal(t, "別名-"+tt.name[:3]+"-"+id, changedDetail["name"])
			require.Equal(t, "CHANGED", changedDetail["publication"])
			require.EqualValues(t, tt.wantTotal, changedDetail["totalCount"])
		})
	}
}

// 公開したことがあるものは、使用不可にしても消せない（NPC のアバターから使われうるため）
func TestDeleteNpcDeck_IsRejectedOncePublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedNpcDeck(t, token, "公開-"+id)

	whenPublished := deleteNpcDeck(t, token, published)
	unavailable := changeNpcDeckAvailability(t, token, published, "UNAVAILABLE")
	whenUnavailable := deleteNpcDeck(t, token, ref(unavailable))

	require.Equal(t, "NpcDeckAlreadyPublishedError", whenPublished["__typename"])
	require.Equal(t, "NpcDeckAlreadyPublishedError", whenUnavailable["__typename"])
}

// 使用可なら、満たしていない条件を、カードの名前を添えてすべて返す。使用不可なら確かめずに公開できる
func TestPublishNpcDeck_RefusesUnmetConditionsOnlyWhenAvailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	card := registerCreature(t, token, "ドラゴン-"+id)["creature"].(map[string]any)
	npcDeck := registerNpcDeck(t, token, "少ない-"+id)
	filled := setNpcDeckCardCounts(t, token, npcDeck, cardCount(card["id"], 3))
	require.Equal(t, "ChangeCardAvailabilitySuccess", changeCardAvailability(t, token, card, "UNAVAILABLE")["__typename"])

	refused := publishMaster(t, token, "NPC_DECK", filled)
	unavailable := changeNpcDeckAvailability(t, token, ref(filled), "UNAVAILABLE")
	published := publishMaster(t, token, "NPC_DECK", unavailable)

	references := []any{map[string]any{"kind": "CARD", "id": card["id"], "name": "ドラゴン-" + id}}
	require.Equal(t, map[string]any{"__typename": "MasterPublishRefused", "problems": []any{
		map[string]any{"__typename": "DeckTotalCardCountMismatchedProblem", "totalCount": float64(3), "requiredCount": float64(40)},
		map[string]any{"__typename": "ReferencesUnavailableProblem", "references": references},
		map[string]any{"__typename": "ReferencesUnpublishedProblem", "references": references},
	}}, refused)
	require.Equal(t, "MasterPublished", published["__typename"])
}

// 公開は中身が同じでも何度でもでき、使用可否の同じ値への変更は revision を進めない
func TestPublishNpcDeck_CanBeRepeatedAndShowsChangedUntilRepublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published, _ := publishedNpcDeck(t, token, "初心者-"+testhelper.UniqueID(t))

	again := requirePublished(t, token, "NPC_DECK", published)
	againDetail := waitNpcDeck(t, token, published["id"], again["revision"])
	unavailable := changeNpcDeckAvailability(t, token, again, "UNAVAILABLE")
	same := changeNpcDeckAvailability(t, token, ref(unavailable), "UNAVAILABLE")
	unavailableDetail := waitNpcDeck(t, token, published["id"], unavailable["revision"])
	republished := requirePublished(t, token, "NPC_DECK", unavailable)
	republishedDetail := waitNpcDeck(t, token, published["id"], republished["revision"])

	require.NotEqual(t, published["revision"], again["revision"])
	require.Equal(t, "PUBLISHED", againDetail["publication"])
	require.Equal(t, "ChangeNpcDeckAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, unavailable, same)
	require.Equal(t, "UNAVAILABLE", unavailableDetail["availability"])
	require.Equal(t, "CHANGED", unavailableDetail["publication"])
	require.Equal(t, "UNAVAILABLE", republishedDetail["availability"])
	require.Equal(t, "PUBLISHED", republishedDetail["publication"])
}

// 比べるのは操作の revision のタグだけ。枚数の変更は枚数と削除の操作の、使用可否の変更は使用可否と削除の操作の revision を古くする
func TestNpcDeckMutations_ReturnRevisionConflictWhenNpcDeckChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	countsChanged := registerNpcDeck(t, token, "枚数-"+id)
	require.Equal(t, "SetNpcDeckCardCountsSuccess", setNpcDeckCardCounts(t, token, countsChanged, cardCount(cardID, 1))["__typename"])
	availabilityChanged := registerNpcDeck(t, token, "使用可否-"+id)
	require.Equal(t, "ChangeNpcDeckAvailabilitySuccess", changeNpcDeckAvailability(t, token, availabilityChanged, "UNAVAILABLE")["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "set_card_counts_after_counts", stale: countsChanged, mutation: setNpcDeckCardCountsMutation, field: "setNpcDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 2)}}},
		{name: "delete_after_counts", stale: countsChanged, mutation: deleteNpcDeckMutation, field: "deleteNpcDeck"},
		{name: "change_availability_after_availability", stale: availabilityChanged, mutation: changeNpcDeckAvailabilityMutation, field: "changeNpcDeckAvailability", extra: map[string]any{"availability": "AVAILABLE"}},
		{name: "delete_after_availability", stale: availabilityChanged, mutation: deleteNpcDeckMutation, field: "deleteNpcDeck"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := npcDeckOperation(t, token, tt.mutation, tt.field, npcDeckInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 使用可否の操作は枚数を読まないので、枚数の変更で revision を古くしない。公開は今の姿をまるごと出すので断る
func TestNpcDeckMutations_CountsChangeStalesPublishButNotAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	// 公開の条件の誤りが先に返らないよう、枚数を変えた後も条件を満たす形にする
	published, _ := publishedNpcDeck(t, token, "初心者-"+id)
	_, replacement := fullCards(t, token, "入れ替え-"+id)
	removed := waitNpcDeck(t, token, published["id"], published["revision"])["cards"].([]any)
	for _, card := range removed {
		replacement = append(replacement, cardCount(card.(map[string]any)["card"].(map[string]any)["id"], 0))
	}

	counted := setNpcDeckCardCounts(t, token, published, replacement...)
	availability := changeNpcDeckAvailability(t, token, published, "AVAILABLE")
	stale := publishMaster(t, token, "NPC_DECK", published)

	require.Equal(t, "SetNpcDeckCardCountsSuccess", counted["__typename"])
	require.Equal(t, "ChangeNpcDeckAvailabilitySuccess", availability["__typename"])
	require.Equal(t, "RevisionConflictError", stale["__typename"])
}

// 名前の変更は、名前を変える操作と削除の revision を古くする
func TestNpcDeckMutations_ReturnRevisionConflictWhenNameChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	stale := registerNpcDeck(t, token, "初心者-"+id)
	require.Equal(t, "RenameNpcDeckSuccess", renameNpcDeck(t, token, stale, "中級者-"+id)["__typename"])
	tests := []struct {
		name     string
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "rename", mutation: renameNpcDeckMutation, field: "renameNpcDeck", extra: map[string]any{"name": "上級者-" + id}},
		{name: "delete", mutation: deleteNpcDeckMutation, field: "deleteNpcDeck"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := npcDeckOperation(t, token, tt.mutation, tt.field, npcDeckInput(stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前を変えても、名前を変える前に見た revision で枚数を変えられる（枚数の操作は名前を読まないため）
func TestRenameNpcDeck_DoesNotMakeTheRevisionStaleForCardCounts(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	npcDeck := registerNpcDeck(t, token, "初心者-"+id)
	require.Equal(t, "RenameNpcDeckSuccess", renameNpcDeck(t, token, npcDeck, "中級者-"+id)["__typename"])

	changed := setNpcDeckCardCounts(t, token, npcDeck, cardCount(cardID, 1))

	require.Equal(t, "SetNpcDeckCardCountsSuccess", changed["__typename"])
}

func TestDeleteNpcDeck_RemovesUnpublishedNpcDeck(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	npcDeck := registerNpcDeck(t, token, "初心者-"+testhelper.UniqueID(t))
	waitNpcDeck(t, token, npcDeck["id"], npcDeck["revision"])

	result := deleteNpcDeck(t, token, npcDeck)

	require.Equal(t, map[string]any{"__typename": "DeleteNpcDeckSuccess", "id": npcDeck["id"]}, result)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		found, err := client.TryData(t.Context(), token, npcDeckQuery, map[string]any{"id": npcDeck["id"]}, "npcDeck")
		if assert.NoError(c, err) {
			assert.Equal(c, "NpcDeckNotFoundError", found["__typename"])
		}
	})
}

func TestNpcDeckOperations_ReturnResultTypeWhenNotFoundOrNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}
	withExtra := func(extra map[string]any) map[string]any {
		return npcDeckInput(unknown, extra)
	}
	tests := []struct {
		name      string
		token     string
		operation string
		field     string
		variables map[string]any
		want      string
	}{
		{name: "detail_of_unknown", token: operators.Token(t), operation: npcDeckQuery, field: "npcDeck",
			variables: map[string]any{"id": uuid.NewString()}, want: "NpcDeckNotFoundError"},
		{name: "rename_unknown", token: operators.Token(t), operation: renameNpcDeckMutation, field: "renameNpcDeck",
			variables: map[string]any{"input": withExtra(map[string]any{"name": "初心者-" + testhelper.UniqueID(t)})}, want: "NpcDeckNotFoundError"},
		{name: "set_card_counts_unknown", token: operators.Token(t), operation: setNpcDeckCardCountsMutation, field: "setNpcDeckCardCounts",
			variables: map[string]any{"input": withExtra(map[string]any{"cards": []any{}})}, want: "NpcDeckNotFoundError"},
		{name: "delete_unknown", token: operators.Token(t), operation: deleteNpcDeckMutation, field: "deleteNpcDeck",
			variables: map[string]any{"input": unknown}, want: "NpcDeckNotFoundError"},
		{name: "change_availability_unknown", token: operators.Token(t), operation: changeNpcDeckAvailabilityMutation, field: "changeNpcDeckAvailability",
			variables: map[string]any{"input": withExtra(map[string]any{"availability": "AVAILABLE"})}, want: "NpcDeckNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: npcDecksListQuery, field: "npcDecks",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerNpcDeckMutation, field: "registerNpcDeck",
			variables: map[string]any{"input": map[string]any{"name": "初心者-" + testhelper.UniqueID(t)}}, want: "ForbiddenError"},
		{name: "change_availability_by_not_operator", token: notOperator, operation: changeNpcDeckAvailabilityMutation, field: "changeNpcDeckAvailability",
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

// 削除した NPC のデッキへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す
func TestNpcDeckMutations_ReturnDeletedErrorAfterDeletion(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	npcDeck := registerNpcDeck(t, token, "初心者-"+id)
	require.Equal(t, "DeleteNpcDeckSuccess", deleteNpcDeck(t, token, npcDeck)["__typename"])

	renamed := renameNpcDeck(t, token, npcDeck, "中級者-"+id)
	published := publishMaster(t, token, "NPC_DECK", npcDeck)

	require.Equal(t, "NpcDeckDeletedError", renamed["__typename"])
	require.Equal(t, "MasterNotFoundError", published["__typename"])
}
