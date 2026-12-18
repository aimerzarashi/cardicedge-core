package studio_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const npcDeckFields = `id name status totalCount revision registeredAt updatedAt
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

const publishNpcDeckMutation = `mutation ($input: PublishNpcDeckInput!) {
	publishNpcDeck(input: $input) {
		__typename
		... on PublishNpcDeckSuccess { id revision }
	}
}`

const retireNpcDeckMutation = `mutation ($input: RetireNpcDeckInput!) {
	retireNpcDeck(input: $input) {
		__typename
		... on RetireNpcDeckSuccess { id revision }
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

func publishNpcDeck(t *testing.T, token string, npcDeck map[string]any) map[string]any {
	t.Helper()
	return npcDeckOperation(t, token, publishNpcDeckMutation, "publishNpcDeck", npcDeckInput(npcDeck, nil))
}

func retireNpcDeck(t *testing.T, token string, npcDeck map[string]any) map[string]any {
	t.Helper()
	return npcDeckOperation(t, token, retireNpcDeckMutation, "retireNpcDeck", npcDeckInput(npcDeck, nil))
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

// 合計がちょうど 40 枚の NPC のデッキ（4 枚ずつ 10 種類のクリーチャー。準備中）を作り、{id, revision} と入れたカードの {id, revision} を返す
func fullNpcDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	npcDeck := registerNpcDeck(t, token, name)
	creatures := []map[string]any{}
	cards := []map[string]any{}
	for i := range 10 {
		creature := registerPublishedCreature(t, token, fmt.Sprintf("c%d-%s", i, name))
		creatures = append(creatures, creature)
		cards = append(cards, cardCount(creature["id"], 4))
	}
	filled := setNpcDeckCardCounts(t, token, npcDeck, cards...)
	require.Equal(t, "SetNpcDeckCardCountsSuccess", filled["__typename"])
	return ref(filled), creatures
}

// 公開した、合計がちょうど 40 枚の NPC のデッキを作る
func publishedNpcDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	npcDeck, creatures := fullNpcDeck(t, token, name)
	published := publishNpcDeck(t, token, npcDeck)
	require.Equal(t, "PublishNpcDeckSuccess", published["__typename"])
	return ref(published), creatures
}

func TestRegisterNpcDeck_ListsDraftNpcDeck(t *testing.T) {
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
	require.Equal(t, "DRAFT", node["status"])
	require.EqualValues(t, 0, node["totalCount"])
	require.Empty(t, node["cards"])
	require.Equal(t, node["registeredAt"], node["updatedAt"])
	detail := waitNpcDeck(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestNpcDecks_FiltersByStatusAndRejectsEmptyStatuses(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerNpcDeck(t, token, "初心者-"+id)
	waitNpcDeck(t, token, registered["id"], registered["revision"])

	draft := client.Data(t, token, npcDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": []any{"DRAFT"}}}, "npcDecks")
	published := client.Data(t, token, npcDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": []any{"PUBLISHED", "RETIRED"}}}, "npcDecks")
	empty := client.Data(t, token, npcDecksListQuery, map[string]any{"filter": map[string]any{"statuses": []any{}}}, "npcDecks")

	require.Len(t, draft["edges"], 1)
	require.Empty(t, published["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.statuses"},
	}}, empty)
}

// 名前は状態によらず、すべての NPC のデッキの中で一意。削除すると使えるようになる
func TestNpcDeckName_IsUniqueAmongAllNpcDecksRegardlessOfStatus(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedNpcDeck(t, token, "公開-"+id)
	draft := registerNpcDeck(t, token, "準備中-"+id)

	sameAsPublished := npcDeckOperation(t, token, registerNpcDeckMutation, "registerNpcDeck", map[string]any{"name": " 公開-" + id})
	renameToPublished := renameNpcDeck(t, token, draft, "公開-"+id)
	retired := retireNpcDeck(t, token, published)
	sameAsRetired := npcDeckOperation(t, token, registerNpcDeckMutation, "registerNpcDeck", map[string]any{"name": "公開-" + id})
	deleted := deleteNpcDeck(t, token, draft)
	reused := npcDeckOperation(t, token, registerNpcDeckMutation, "registerNpcDeck", map[string]any{"name": "準備中-" + id})

	require.Equal(t, "NpcDeckNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "NpcDeckNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "RetireNpcDeckSuccess", retired["__typename"])
	require.Equal(t, "NpcDeckNameAlreadyInUseError", sameAsRetired["__typename"])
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

// 新しく入れるカードは公開中だけ（2026-12-14 オーナー。core#228）
func TestSetNpcDeckCardCounts_RejectsNewCardNotPublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	draftCard := registerCreature(t, token, "下書き-"+id)["creature"].(map[string]any)["id"]
	npcDeck := registerNpcDeck(t, token, "初心者-"+id)

	result := setNpcDeckCardCounts(t, token, npcDeck, cardCount(draftCard, 1))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldUnavailable", "field": "cards.0.cardId"},
	}}, result)
}

// 名前と枚数は状態によらず変えられ、変えた後に決まりの合計でなくてもよい（合計は選ぶときに確かめる）
func TestNpcDeckEditing_IsAllowedInAnyStatus(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, publishedCards := publishedNpcDeck(t, token, "公開-"+id)
	retired, retiredCards := publishedNpcDeck(t, token, "使用不可-"+id)
	retired = ref(retireNpcDeck(t, token, retired))
	replacement := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	tests := []struct {
		name      string
		npcDeck   map[string]any
		cards     []map[string]any
		wantTotal int
	}{
		// 1 種類目の 4 枚を外して別のカードを 1 枚入れ、合計を 37 枚にする
		{name: "published", npcDeck: published, cards: []map[string]any{cardCount(publishedCards[0]["id"], 0), cardCount(replacement, 1)}, wantTotal: 37},
		{name: "retired", npcDeck: retired, cards: []map[string]any{cardCount(retiredCards[0]["id"], 3)}, wantTotal: 39},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renameNpcDeck(t, token, tt.npcDeck, "別名-"+tt.name+"-"+id)
			require.Equal(t, "RenameNpcDeckSuccess", renamed["__typename"])

			changed := setNpcDeckCardCounts(t, token, ref(renamed), tt.cards...)

			require.Equal(t, "SetNpcDeckCardCountsSuccess", changed["__typename"])
			changedDetail := waitNpcDeck(t, token, tt.npcDeck["id"], changed["revision"])
			require.Equal(t, "別名-"+tt.name+"-"+id, changedDetail["name"])
			require.EqualValues(t, tt.wantTotal, changedDetail["totalCount"])
		})
	}
}

// 消せるのは準備中だけ（公開したものはNPC のアバターから使われうるため）
func TestDeleteNpcDeck_IsRejectedUnlessDraft(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedNpcDeck(t, token, "公開-"+id)
	retired, _ := publishedNpcDeck(t, token, "使用不可-"+id)
	retired = ref(retireNpcDeck(t, token, retired))
	tests := []struct {
		name    string
		npcDeck map[string]any
	}{
		{name: "published", npcDeck: published},
		{name: "retired", npcDeck: retired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := deleteNpcDeck(t, token, tt.npcDeck)

			require.Equal(t, "NpcDeckNotDraftError", result["__typename"])
		})
	}
}

// 公開はカードの構成を見ない。合計が 40 枚に届かないデッキも、使用不可のカードが入ったデッキも公開できる
func TestPublishNpcDeck_DoesNotCheckTheCards(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	short := registerNpcDeck(t, token, "少ない-"+id)
	shortFilled := setNpcDeckCardCounts(t, token, short, cardCount(registerPublishedCreature(t, token, "ドラゴン-"+id)["id"], 3))
	full, creatures := fullNpcDeck(t, token, "満杯-"+id)
	retiredCard := retireCard(t, token, creatures[0]["id"], creatures[0]["revision"])
	require.Equal(t, "RetireCardSuccess", retiredCard["__typename"])

	shortResult := publishNpcDeck(t, token, ref(shortFilled))
	fullResult := publishNpcDeck(t, token, full)

	require.Equal(t, "PublishNpcDeckSuccess", shortResult["__typename"])
	require.Equal(t, "PublishNpcDeckSuccess", fullResult["__typename"])
}

// 公開中の数に上限は無い。同じ状態への操作は変わらず、revision も進まない
func TestPublishNpcDeck_HasNoLimitAndSameStatusOperationsKeepRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	first, _ := fullNpcDeck(t, token, "一-"+id)
	second, _ := fullNpcDeck(t, token, "二-"+id)
	third, _ := fullNpcDeck(t, token, "三-"+id)
	draftRetire := retireNpcDeck(t, token, first)
	require.Equal(t, "InvalidNpcDeckStatusTransitionError", draftRetire["__typename"])

	firstPublished := publishNpcDeck(t, token, first)
	secondPublished := publishNpcDeck(t, token, second)
	thirdPublished := publishNpcDeck(t, token, third)
	samePublished := publishNpcDeck(t, token, ref(firstPublished))
	retired := retireNpcDeck(t, token, ref(firstPublished))
	sameRetired := retireNpcDeck(t, token, ref(retired))
	republished := publishNpcDeck(t, token, ref(retired))

	require.Equal(t, "PublishNpcDeckSuccess", firstPublished["__typename"])
	require.Equal(t, "PublishNpcDeckSuccess", secondPublished["__typename"])
	require.Equal(t, "PublishNpcDeckSuccess", thirdPublished["__typename"])
	require.Equal(t, firstPublished, samePublished)
	require.Equal(t, "RetireNpcDeckSuccess", retired["__typename"])
	require.NotEqual(t, firstPublished["revision"], retired["revision"])
	require.Equal(t, retired, sameRetired)
	require.Equal(t, "PublishNpcDeckSuccess", republished["__typename"])
	detail := waitNpcDeck(t, token, first["id"], republished["revision"])
	require.Equal(t, "PUBLISHED", detail["status"])
}

// 比べるのは操作が読む境界だけ。枚数の変更は枚数と削除の操作の、状態の変更は状態と削除の操作の revision を古くする
func TestNpcDeckMutations_ReturnRevisionConflictWhenNpcDeckChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	countsChanged := registerNpcDeck(t, token, "枚数-"+id)
	require.Equal(t, "SetNpcDeckCardCountsSuccess", setNpcDeckCardCounts(t, token, countsChanged, cardCount(cardID, 1))["__typename"])
	statusChanged := registerNpcDeck(t, token, "状態-"+id)
	require.Equal(t, "PublishNpcDeckSuccess", publishNpcDeck(t, token, statusChanged)["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "set_card_counts_after_counts", stale: countsChanged, mutation: setNpcDeckCardCountsMutation, field: "setNpcDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 2)}}},
		{name: "delete_after_counts", stale: countsChanged, mutation: deleteNpcDeckMutation, field: "deleteNpcDeck"},
		{name: "publish_after_status", stale: statusChanged, mutation: publishNpcDeckMutation, field: "publishNpcDeck"},
		{name: "retire_after_status", stale: statusChanged, mutation: retireNpcDeckMutation, field: "retireNpcDeck"},
		{name: "set_card_counts_after_status", stale: statusChanged, mutation: setNpcDeckCardCountsMutation, field: "setNpcDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 1)}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := npcDeckOperation(t, token, tt.mutation, tt.field, npcDeckInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 公開は枚数のタグを読まないので、枚数の変更で revision を古くしない
func TestNpcDeckMutations_CountsChangeDoesNotStalePublish(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	npcDeck := registerNpcDeck(t, token, "初心者-"+id)

	counted := setNpcDeckCardCounts(t, token, npcDeck, cardCount(cardID, 1))
	published := publishNpcDeck(t, token, npcDeck)

	require.Equal(t, "SetNpcDeckCardCountsSuccess", counted["__typename"])
	require.Equal(t, "PublishNpcDeckSuccess", published["__typename"])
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

func TestDeleteNpcDeck_RemovesDraftNpcDeck(t *testing.T) {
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
		{name: "publish_unknown", token: operators.Token(t), operation: publishNpcDeckMutation, field: "publishNpcDeck",
			variables: map[string]any{"input": unknown}, want: "NpcDeckNotFoundError"},
		{name: "retire_unknown", token: operators.Token(t), operation: retireNpcDeckMutation, field: "retireNpcDeck",
			variables: map[string]any{"input": unknown}, want: "NpcDeckNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: npcDecksListQuery, field: "npcDecks",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerNpcDeckMutation, field: "registerNpcDeck",
			variables: map[string]any{"input": map[string]any{"name": "初心者-" + testhelper.UniqueID(t)}}, want: "ForbiddenError"},
		{name: "publish_by_not_operator", token: notOperator, operation: publishNpcDeckMutation, field: "publishNpcDeck",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "retire_by_not_operator", token: notOperator, operation: retireNpcDeckMutation, field: "retireNpcDeck",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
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
	published := publishNpcDeck(t, token, npcDeck)

	require.Equal(t, "NpcDeckDeletedError", renamed["__typename"])
	require.Equal(t, "NpcDeckDeletedError", published["__typename"])
}
