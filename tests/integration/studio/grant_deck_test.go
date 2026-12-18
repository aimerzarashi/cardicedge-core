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

const grantDeckFields = `id name status totalCount revision registeredAt updatedAt
	cards { count card { __typename id name } }`

const grantDeckQuery = `query ($id: UUID!) {
	grantDeck(id: $id) {
		__typename
		... on GrantDeck { ` + grantDeckFields + ` }
	}
}`

const grantDecksListQuery = `query ($filter: GrantDeckFilter, $first: Int, $after: String) {
	grantDecks(filter: $filter, first: $first, after: $after) {
		__typename
		... on GrantDeckConnection {
			edges { cursor node { ` + grantDeckFields + ` } }
			pageInfo { hasNextPage }
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const grantDeckErrorFields = `... on ValidationErrors { errors { __typename field ... on FieldOutOfRange { min max } ... on FieldTotalTooLarge { max } } }`

const registerGrantDeckMutation = `mutation ($input: RegisterGrantDeckInput!) {
	registerGrantDeck(input: $input) {
		__typename
		... on RegisterGrantDeckSuccess { id revision }
		` + grantDeckErrorFields + `
	}
}`

const renameGrantDeckMutation = `mutation ($input: RenameGrantDeckInput!) {
	renameGrantDeck(input: $input) {
		__typename
		... on RenameGrantDeckSuccess { id revision }
		` + grantDeckErrorFields + `
	}
}`

const setGrantDeckCardCountsMutation = `mutation ($input: SetGrantDeckCardCountsInput!) {
	setGrantDeckCardCounts(input: $input) {
		__typename
		... on SetGrantDeckCardCountsSuccess { id revision }
		` + grantDeckErrorFields + `
	}
}`

const deleteGrantDeckMutation = `mutation ($input: DeleteGrantDeckInput!) {
	deleteGrantDeck(input: $input) {
		__typename
		... on DeleteGrantDeckSuccess { id }
	}
}`

const publishGrantDeckMutation = `mutation ($input: PublishGrantDeckInput!) {
	publishGrantDeck(input: $input) {
		__typename
		... on PublishGrantDeckSuccess { id revision }
	}
}`

const retireGrantDeckMutation = `mutation ($input: RetireGrantDeckInput!) {
	retireGrantDeck(input: $input) {
		__typename
		... on RetireGrantDeckSuccess { id revision }
	}
}`

func grantDeckOperation(t *testing.T, token, mutation, field string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, mutation, map[string]any{"input": input}, field)
}

func registerGrantDeck(t *testing.T, token, name string) map[string]any {
	t.Helper()
	result := grantDeckOperation(t, token, registerGrantDeckMutation, "registerGrantDeck", map[string]any{"name": name})
	require.Equal(t, "RegisterGrantDeckSuccess", result["__typename"])
	return result
}

func grantDeckInput(grantDeck map[string]any, extra map[string]any) map[string]any {
	input := map[string]any{"id": grantDeck["id"], "revision": grantDeck["revision"]}
	for k, v := range extra {
		input[k] = v
	}
	return input
}

func renameGrantDeck(t *testing.T, token string, grantDeck map[string]any, name string) map[string]any {
	t.Helper()
	return grantDeckOperation(t, token, renameGrantDeckMutation, "renameGrantDeck", grantDeckInput(grantDeck, map[string]any{"name": name}))
}

func setGrantDeckCardCounts(t *testing.T, token string, grantDeck map[string]any, cards ...map[string]any) map[string]any {
	t.Helper()
	return grantDeckOperation(t, token, setGrantDeckCardCountsMutation, "setGrantDeckCardCounts", grantDeckInput(grantDeck, map[string]any{"cards": cards}))
}

func publishGrantDeck(t *testing.T, token string, grantDeck map[string]any) map[string]any {
	t.Helper()
	return grantDeckOperation(t, token, publishGrantDeckMutation, "publishGrantDeck", grantDeckInput(grantDeck, nil))
}

func retireGrantDeck(t *testing.T, token string, grantDeck map[string]any) map[string]any {
	t.Helper()
	return grantDeckOperation(t, token, retireGrantDeckMutation, "retireGrantDeck", grantDeckInput(grantDeck, nil))
}

func deleteGrantDeck(t *testing.T, token string, grantDeck map[string]any) map[string]any {
	t.Helper()
	return grantDeckOperation(t, token, deleteGrantDeckMutation, "deleteGrantDeck", grantDeckInput(grantDeck, nil))
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitGrantDeck(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var grantDeck map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		grantDeck, err = client.TryData(t.Context(), token, grantDeckQuery, map[string]any{"id": id}, "grantDeck")
		if assert.NoError(c, err) {
			assert.Equal(c, "GrantDeck", grantDeck["__typename"])
			assert.Equal(c, revision, grantDeck["revision"])
		}
	})
	return grantDeck
}

// 合計がちょうど 40 枚の配布デッキ（4 枚ずつ 10 種類のクリーチャー。準備中）を作り、{id, revision} と入れたカードの {id, revision} を返す
func fullGrantDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	grantDeck := registerGrantDeck(t, token, name)
	creatures := []map[string]any{}
	cards := []map[string]any{}
	for i := range 10 {
		creature := registerPublishedCreature(t, token, fmt.Sprintf("c%d-%s", i, name))
		creatures = append(creatures, creature)
		cards = append(cards, cardCount(creature["id"], 4))
	}
	filled := setGrantDeckCardCounts(t, token, grantDeck, cards...)
	require.Equal(t, "SetGrantDeckCardCountsSuccess", filled["__typename"])
	return ref(filled), creatures
}

// 公開した、合計がちょうど 40 枚の配布デッキを作る
func publishedGrantDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	grantDeck, creatures := fullGrantDeck(t, token, name)
	published := publishGrantDeck(t, token, grantDeck)
	require.Equal(t, "PublishGrantDeckSuccess", published["__typename"])
	return ref(published), creatures
}

func TestRegisterGrantDeck_ListsDraftGrantDeck(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)

	registered := registerGrantDeck(t, token, " 初心者-"+id+" ")

	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, grantDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "grantDecks")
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
	detail := waitGrantDeck(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestGrantDecks_FiltersByStatusAndRejectsEmptyStatuses(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerGrantDeck(t, token, "初心者-"+id)
	waitGrantDeck(t, token, registered["id"], registered["revision"])

	draft := client.Data(t, token, grantDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": []any{"DRAFT"}}}, "grantDecks")
	published := client.Data(t, token, grantDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": []any{"PUBLISHED", "RETIRED"}}}, "grantDecks")
	empty := client.Data(t, token, grantDecksListQuery, map[string]any{"filter": map[string]any{"statuses": []any{}}}, "grantDecks")

	require.Len(t, draft["edges"], 1)
	require.Empty(t, published["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.statuses"},
	}}, empty)
}

// 名前は状態によらず、すべての配布デッキの中で一意。削除すると使えるようになる
func TestGrantDeckName_IsUniqueAmongAllGrantDecksRegardlessOfStatus(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedGrantDeck(t, token, "公開-"+id)
	draft := registerGrantDeck(t, token, "準備中-"+id)

	sameAsPublished := grantDeckOperation(t, token, registerGrantDeckMutation, "registerGrantDeck", map[string]any{"name": " 公開-" + id})
	renameToPublished := renameGrantDeck(t, token, draft, "公開-"+id)
	retired := retireGrantDeck(t, token, published)
	sameAsRetired := grantDeckOperation(t, token, registerGrantDeckMutation, "registerGrantDeck", map[string]any{"name": "公開-" + id})
	deleted := deleteGrantDeck(t, token, draft)
	reused := grantDeckOperation(t, token, registerGrantDeckMutation, "registerGrantDeck", map[string]any{"name": "準備中-" + id})

	require.Equal(t, "GrantDeckNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "GrantDeckNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "RetireGrantDeckSuccess", retired["__typename"])
	require.Equal(t, "GrantDeckNameAlreadyInUseError", sameAsRetired["__typename"])
	require.Equal(t, "DeleteGrantDeckSuccess", deleted["__typename"])
	require.Equal(t, "RegisterGrantDeckSuccess", reused["__typename"])
}

func TestSetGrantDeckCardCounts_ShowsCardsInCardListOrder(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	spellID := registerPublishedSpell(t, token, "ファイアボール-"+id)["id"]
	dragonID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	grantDeck := registerGrantDeck(t, token, "初心者-"+id)

	result := setGrantDeckCardCounts(t, token, grantDeck, cardCount(spellID, 1), cardCount(dragonID, 3))

	require.Equal(t, "SetGrantDeckCardCountsSuccess", result["__typename"])
	require.Equal(t, grantDeck["id"], result["id"])
	detail := waitGrantDeck(t, token, grantDeck["id"], result["revision"])
	require.Equal(t, []any{
		map[string]any{"count": float64(3), "card": map[string]any{"__typename": "Creature", "id": dragonID, "name": "ドラゴン-" + id}},
		map[string]any{"count": float64(1), "card": map[string]any{"__typename": "Spell", "id": spellID, "name": "ファイアボール-" + id}},
	}, detail["cards"])
	require.EqualValues(t, 4, detail["totalCount"])
}

// 誤りは位置を含む項目名で返し、どれか 1 つでも誤りがあれば何も変えない
func TestSetGrantDeckCardCounts_ReturnsFieldErrorPerCard(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	grantDeck := registerGrantDeck(t, token, "初心者-"+id)

	result := setGrantDeckCardCounts(t, token, grantDeck,
		cardCount(published, 2), cardCount(uuid.NewString(), 1), cardCount(published, 5))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldNotFound", "field": "cards.1.cardId"},
		map[string]any{"__typename": "FieldDuplicated", "field": "cards.2.cardId"},
		map[string]any{"__typename": "FieldOutOfRange", "field": "cards.2.count", "min": float64(0), "max": float64(4)},
	}}, result)
}

// 新しく入れるカードは公開中だけ（2026-12-14 オーナー。core#228）
func TestSetGrantDeckCardCounts_RejectsNewCardNotPublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	draftCard := registerCreature(t, token, "下書き-"+id)["creature"].(map[string]any)["id"]
	grantDeck := registerGrantDeck(t, token, "初心者-"+id)

	result := setGrantDeckCardCounts(t, token, grantDeck, cardCount(draftCard, 1))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldUnavailable", "field": "cards.0.cardId"},
	}}, result)
}

// 名前と枚数は状態によらず変えられ、変えた後に決まりの合計でなくてもよい（合計は選ぶときに確かめる）
func TestGrantDeckEditing_IsAllowedInAnyStatus(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, publishedCards := publishedGrantDeck(t, token, "公開-"+id)
	retired, retiredCards := publishedGrantDeck(t, token, "使用不可-"+id)
	retired = ref(retireGrantDeck(t, token, retired))
	replacement := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	tests := []struct {
		name      string
		grantDeck map[string]any
		cards     []map[string]any
		wantTotal int
	}{
		// 1 種類目の 4 枚を外して別のカードを 1 枚入れ、合計を 37 枚にする
		{name: "published", grantDeck: published, cards: []map[string]any{cardCount(publishedCards[0]["id"], 0), cardCount(replacement, 1)}, wantTotal: 37},
		{name: "retired", grantDeck: retired, cards: []map[string]any{cardCount(retiredCards[0]["id"], 3)}, wantTotal: 39},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renameGrantDeck(t, token, tt.grantDeck, "別名-"+tt.name+"-"+id)
			require.Equal(t, "RenameGrantDeckSuccess", renamed["__typename"])

			changed := setGrantDeckCardCounts(t, token, ref(renamed), tt.cards...)

			require.Equal(t, "SetGrantDeckCardCountsSuccess", changed["__typename"])
			changedDetail := waitGrantDeck(t, token, tt.grantDeck["id"], changed["revision"])
			require.Equal(t, "別名-"+tt.name+"-"+id, changedDetail["name"])
			require.EqualValues(t, tt.wantTotal, changedDetail["totalCount"])
		})
	}
}

// 消せるのは準備中だけ（公開したものはスターターセットから使われうるため）
func TestDeleteGrantDeck_IsRejectedUnlessDraft(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedGrantDeck(t, token, "公開-"+id)
	retired, _ := publishedGrantDeck(t, token, "使用不可-"+id)
	retired = ref(retireGrantDeck(t, token, retired))
	tests := []struct {
		name      string
		grantDeck map[string]any
	}{
		{name: "published", grantDeck: published},
		{name: "retired", grantDeck: retired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := deleteGrantDeck(t, token, tt.grantDeck)

			require.Equal(t, "GrantDeckNotDraftError", result["__typename"])
		})
	}
}

// 公開はカードの構成を見ない。合計が 40 枚に届かないデッキも、使用不可のカードが入ったデッキも公開できる
func TestPublishGrantDeck_DoesNotCheckTheCards(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	short := registerGrantDeck(t, token, "少ない-"+id)
	shortFilled := setGrantDeckCardCounts(t, token, short, cardCount(registerPublishedCreature(t, token, "ドラゴン-"+id)["id"], 3))
	full, creatures := fullGrantDeck(t, token, "満杯-"+id)
	retiredCard := retireCard(t, token, creatures[0]["id"], creatures[0]["revision"])
	require.Equal(t, "RetireCardSuccess", retiredCard["__typename"])

	shortResult := publishGrantDeck(t, token, ref(shortFilled))
	fullResult := publishGrantDeck(t, token, full)

	require.Equal(t, "PublishGrantDeckSuccess", shortResult["__typename"])
	require.Equal(t, "PublishGrantDeckSuccess", fullResult["__typename"])
}

// 公開中の数に上限は無い。同じ状態への操作は変わらず、revision も進まない
func TestPublishGrantDeck_HasNoLimitAndSameStatusOperationsKeepRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	first, _ := fullGrantDeck(t, token, "一-"+id)
	second, _ := fullGrantDeck(t, token, "二-"+id)
	third, _ := fullGrantDeck(t, token, "三-"+id)
	draftRetire := retireGrantDeck(t, token, first)
	require.Equal(t, "InvalidGrantDeckStatusTransitionError", draftRetire["__typename"])

	firstPublished := publishGrantDeck(t, token, first)
	secondPublished := publishGrantDeck(t, token, second)
	thirdPublished := publishGrantDeck(t, token, third)
	samePublished := publishGrantDeck(t, token, ref(firstPublished))
	retired := retireGrantDeck(t, token, ref(firstPublished))
	sameRetired := retireGrantDeck(t, token, ref(retired))
	republished := publishGrantDeck(t, token, ref(retired))

	require.Equal(t, "PublishGrantDeckSuccess", firstPublished["__typename"])
	require.Equal(t, "PublishGrantDeckSuccess", secondPublished["__typename"])
	require.Equal(t, "PublishGrantDeckSuccess", thirdPublished["__typename"])
	require.Equal(t, firstPublished, samePublished)
	require.Equal(t, "RetireGrantDeckSuccess", retired["__typename"])
	require.NotEqual(t, firstPublished["revision"], retired["revision"])
	require.Equal(t, retired, sameRetired)
	require.Equal(t, "PublishGrantDeckSuccess", republished["__typename"])
	detail := waitGrantDeck(t, token, first["id"], republished["revision"])
	require.Equal(t, "PUBLISHED", detail["status"])
}

// 比べるのは操作の revision のタグだけ。枚数の変更は枚数と削除の操作の、状態の変更は状態と枚数の操作の revision を古くする
// （削除は今の状態から決まる「準備中でない」を先に返すので、公開の後の削除はここに入れない）
func TestGrantDeckMutations_ReturnRevisionConflictWhenGrantDeckChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	countsChanged := registerGrantDeck(t, token, "枚数-"+id)
	require.Equal(t, "SetGrantDeckCardCountsSuccess", setGrantDeckCardCounts(t, token, countsChanged, cardCount(cardID, 1))["__typename"])
	statusChanged := registerGrantDeck(t, token, "状態-"+id)
	require.Equal(t, "PublishGrantDeckSuccess", publishGrantDeck(t, token, statusChanged)["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "set_card_counts_after_counts", stale: countsChanged, mutation: setGrantDeckCardCountsMutation, field: "setGrantDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 2)}}},
		{name: "delete_after_counts", stale: countsChanged, mutation: deleteGrantDeckMutation, field: "deleteGrantDeck"},
		{name: "publish_after_status", stale: statusChanged, mutation: publishGrantDeckMutation, field: "publishGrantDeck"},
		{name: "retire_after_status", stale: statusChanged, mutation: retireGrantDeckMutation, field: "retireGrantDeck"},
		{name: "set_card_counts_after_status", stale: statusChanged, mutation: setGrantDeckCardCountsMutation, field: "setGrantDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 1)}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := grantDeckOperation(t, token, tt.mutation, tt.field, grantDeckInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 公開は枚数のタグを読まないので、枚数の変更で revision を古くしない
func TestGrantDeckMutations_CountsChangeDoesNotStalePublish(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	grantDeck := registerGrantDeck(t, token, "初心者-"+id)

	counted := setGrantDeckCardCounts(t, token, grantDeck, cardCount(cardID, 1))
	published := publishGrantDeck(t, token, grantDeck)

	require.Equal(t, "SetGrantDeckCardCountsSuccess", counted["__typename"])
	require.Equal(t, "PublishGrantDeckSuccess", published["__typename"])
}

// 名前の変更は、名前を変える操作と削除の revision を古くする
func TestGrantDeckMutations_ReturnRevisionConflictWhenNameChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	stale := registerGrantDeck(t, token, "初心者-"+id)
	require.Equal(t, "RenameGrantDeckSuccess", renameGrantDeck(t, token, stale, "中級者-"+id)["__typename"])
	tests := []struct {
		name     string
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "rename", mutation: renameGrantDeckMutation, field: "renameGrantDeck", extra: map[string]any{"name": "上級者-" + id}},
		{name: "delete", mutation: deleteGrantDeckMutation, field: "deleteGrantDeck"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := grantDeckOperation(t, token, tt.mutation, tt.field, grantDeckInput(stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前を変えても、名前を変える前に見た revision で枚数を変えられる（枚数の操作は名前を読まないため）
func TestRenameGrantDeck_DoesNotMakeTheRevisionStaleForCardCounts(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	grantDeck := registerGrantDeck(t, token, "初心者-"+id)
	require.Equal(t, "RenameGrantDeckSuccess", renameGrantDeck(t, token, grantDeck, "中級者-"+id)["__typename"])

	changed := setGrantDeckCardCounts(t, token, grantDeck, cardCount(cardID, 1))

	require.Equal(t, "SetGrantDeckCardCountsSuccess", changed["__typename"])
}

func TestDeleteGrantDeck_RemovesDraftGrantDeck(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	grantDeck := registerGrantDeck(t, token, "初心者-"+testhelper.UniqueID(t))
	waitGrantDeck(t, token, grantDeck["id"], grantDeck["revision"])

	result := deleteGrantDeck(t, token, grantDeck)

	require.Equal(t, map[string]any{"__typename": "DeleteGrantDeckSuccess", "id": grantDeck["id"]}, result)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		found, err := client.TryData(t.Context(), token, grantDeckQuery, map[string]any{"id": grantDeck["id"]}, "grantDeck")
		if assert.NoError(c, err) {
			assert.Equal(c, "GrantDeckNotFoundError", found["__typename"])
		}
	})
}

// 削除した配布デッキへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す
func TestGrantDeckMutations_ReturnDeletedErrorAfterDeletion(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	grantDeck := registerGrantDeck(t, token, "初心者-"+id)
	require.Equal(t, "DeleteGrantDeckSuccess", deleteGrantDeck(t, token, grantDeck)["__typename"])

	renamed := renameGrantDeck(t, token, grantDeck, "中級者-"+id)
	published := publishGrantDeck(t, token, grantDeck)

	require.Equal(t, "GrantDeckDeletedError", renamed["__typename"])
	require.Equal(t, "GrantDeckDeletedError", published["__typename"])
}

func TestGrantDeckOperations_ReturnResultTypeWhenNotFoundOrNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}
	withExtra := func(extra map[string]any) map[string]any {
		return grantDeckInput(unknown, extra)
	}
	tests := []struct {
		name      string
		token     string
		operation string
		field     string
		variables map[string]any
		want      string
	}{
		{name: "detail_of_unknown", token: operators.Token(t), operation: grantDeckQuery, field: "grantDeck",
			variables: map[string]any{"id": uuid.NewString()}, want: "GrantDeckNotFoundError"},
		{name: "rename_unknown", token: operators.Token(t), operation: renameGrantDeckMutation, field: "renameGrantDeck",
			variables: map[string]any{"input": withExtra(map[string]any{"name": "初心者-" + testhelper.UniqueID(t)})}, want: "GrantDeckNotFoundError"},
		{name: "set_card_counts_unknown", token: operators.Token(t), operation: setGrantDeckCardCountsMutation, field: "setGrantDeckCardCounts",
			variables: map[string]any{"input": withExtra(map[string]any{"cards": []any{}})}, want: "GrantDeckNotFoundError"},
		{name: "delete_unknown", token: operators.Token(t), operation: deleteGrantDeckMutation, field: "deleteGrantDeck",
			variables: map[string]any{"input": unknown}, want: "GrantDeckNotFoundError"},
		{name: "publish_unknown", token: operators.Token(t), operation: publishGrantDeckMutation, field: "publishGrantDeck",
			variables: map[string]any{"input": unknown}, want: "GrantDeckNotFoundError"},
		{name: "retire_unknown", token: operators.Token(t), operation: retireGrantDeckMutation, field: "retireGrantDeck",
			variables: map[string]any{"input": unknown}, want: "GrantDeckNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: grantDecksListQuery, field: "grantDecks",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerGrantDeckMutation, field: "registerGrantDeck",
			variables: map[string]any{"input": map[string]any{"name": "初心者-" + testhelper.UniqueID(t)}}, want: "ForbiddenError"},
		{name: "publish_by_not_operator", token: notOperator, operation: publishGrantDeckMutation, field: "publishGrantDeck",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "retire_by_not_operator", token: notOperator, operation: retireGrantDeckMutation, field: "retireGrantDeck",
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
