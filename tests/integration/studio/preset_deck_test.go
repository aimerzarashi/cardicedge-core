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

const presetDeckFields = `id name status totalCount revision registeredAt updatedAt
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

const publishPresetDeckMutation = `mutation ($input: PublishPresetDeckInput!) {
	publishPresetDeck(input: $input) {
		__typename
		... on PublishPresetDeckSuccess { id revision }
	}
}`

const retirePresetDeckMutation = `mutation ($input: RetirePresetDeckInput!) {
	retirePresetDeck(input: $input) {
		__typename
		... on RetirePresetDeckSuccess { id revision }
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

func publishPresetDeck(t *testing.T, token string, presetDeck map[string]any) map[string]any {
	t.Helper()
	return presetDeckOperation(t, token, publishPresetDeckMutation, "publishPresetDeck", presetDeckInput(presetDeck, nil))
}

func retirePresetDeck(t *testing.T, token string, presetDeck map[string]any) map[string]any {
	t.Helper()
	return presetDeckOperation(t, token, retirePresetDeckMutation, "retirePresetDeck", presetDeckInput(presetDeck, nil))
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

// 合計がちょうど 40 枚のプリセットデッキ（4 枚ずつ 10 種類のクリーチャー。準備中）を作り、{id, revision} と入れたカードの {id, revision} を返す
func fullPresetDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	presetDeck := registerPresetDeck(t, token, name)
	creatures := []map[string]any{}
	cards := []map[string]any{}
	for i := range 10 {
		creature := registerPublishedCreature(t, token, fmt.Sprintf("c%d-%s", i, name))
		creatures = append(creatures, creature)
		cards = append(cards, cardCount(creature["id"], 4))
	}
	filled := setPresetDeckCardCounts(t, token, presetDeck, cards...)
	require.Equal(t, "SetPresetDeckCardCountsSuccess", filled["__typename"])
	return ref(filled), creatures
}

// 公開した、合計がちょうど 40 枚のプリセットデッキを作る
func publishedPresetDeck(t *testing.T, token, name string) (map[string]any, []map[string]any) {
	t.Helper()
	presetDeck, creatures := fullPresetDeck(t, token, name)
	published := publishPresetDeck(t, token, presetDeck)
	require.Equal(t, "PublishPresetDeckSuccess", published["__typename"])
	return ref(published), creatures
}

func TestRegisterPresetDeck_ListsDraftPresetDeck(t *testing.T) {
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
	require.Equal(t, "DRAFT", node["status"])
	require.EqualValues(t, 0, node["totalCount"])
	require.Empty(t, node["cards"])
	require.Equal(t, node["registeredAt"], node["updatedAt"])
	detail := waitPresetDeck(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestPresetDecks_FiltersByStatusAndRejectsEmptyStatuses(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerPresetDeck(t, token, "初心者-"+id)
	waitPresetDeck(t, token, registered["id"], registered["revision"])

	draft := client.Data(t, token, presetDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": []any{"DRAFT"}}}, "presetDecks")
	published := client.Data(t, token, presetDecksListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "statuses": []any{"PUBLISHED", "RETIRED"}}}, "presetDecks")
	empty := client.Data(t, token, presetDecksListQuery, map[string]any{"filter": map[string]any{"statuses": []any{}}}, "presetDecks")

	require.Len(t, draft["edges"], 1)
	require.Empty(t, published["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.statuses"},
	}}, empty)
}

// 名前は状態によらず、すべてのプリセットデッキの中で一意。削除すると使えるようになる
func TestPresetDeckName_IsUniqueAmongAllPresetDecksRegardlessOfStatus(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedPresetDeck(t, token, "公開-"+id)
	draft := registerPresetDeck(t, token, "準備中-"+id)

	sameAsPublished := presetDeckOperation(t, token, registerPresetDeckMutation, "registerPresetDeck", map[string]any{"name": " 公開-" + id})
	renameToPublished := renamePresetDeck(t, token, draft, "公開-"+id)
	retired := retirePresetDeck(t, token, published)
	sameAsRetired := presetDeckOperation(t, token, registerPresetDeckMutation, "registerPresetDeck", map[string]any{"name": "公開-" + id})
	deleted := deletePresetDeck(t, token, draft)
	reused := presetDeckOperation(t, token, registerPresetDeckMutation, "registerPresetDeck", map[string]any{"name": "準備中-" + id})

	require.Equal(t, "PresetDeckNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "PresetDeckNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "RetirePresetDeckSuccess", retired["__typename"])
	require.Equal(t, "PresetDeckNameAlreadyInUseError", sameAsRetired["__typename"])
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

// 新しく入れるカードは公開中だけ（2026-12-14 オーナー。core#228）
func TestSetPresetDeckCardCounts_RejectsNewCardNotPublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	draftCard := registerCreature(t, token, "下書き-"+id)["creature"].(map[string]any)["id"]
	presetDeck := registerPresetDeck(t, token, "初心者-"+id)

	result := setPresetDeckCardCounts(t, token, presetDeck, cardCount(draftCard, 1))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldUnavailable", "field": "cards.0.cardId"},
	}}, result)
}

// 名前と枚数は状態によらず変えられ、変えた後に決まりの合計でなくてもよい（合計は選ぶときに確かめる）
func TestPresetDeckEditing_IsAllowedInAnyStatus(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, publishedCards := publishedPresetDeck(t, token, "公開-"+id)
	retired, retiredCards := publishedPresetDeck(t, token, "使用不可-"+id)
	retired = ref(retirePresetDeck(t, token, retired))
	replacement := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	tests := []struct {
		name       string
		presetDeck map[string]any
		cards      []map[string]any
		wantTotal  int
	}{
		// 1 種類目の 4 枚を外して別のカードを 1 枚入れ、合計を 37 枚にする
		{name: "published", presetDeck: published, cards: []map[string]any{cardCount(publishedCards[0]["id"], 0), cardCount(replacement, 1)}, wantTotal: 37},
		{name: "retired", presetDeck: retired, cards: []map[string]any{cardCount(retiredCards[0]["id"], 3)}, wantTotal: 39},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renamePresetDeck(t, token, tt.presetDeck, "別名-"+tt.name+"-"+id)
			require.Equal(t, "RenamePresetDeckSuccess", renamed["__typename"])

			changed := setPresetDeckCardCounts(t, token, ref(renamed), tt.cards...)

			require.Equal(t, "SetPresetDeckCardCountsSuccess", changed["__typename"])
			changedDetail := waitPresetDeck(t, token, tt.presetDeck["id"], changed["revision"])
			require.Equal(t, "別名-"+tt.name+"-"+id, changedDetail["name"])
			require.EqualValues(t, tt.wantTotal, changedDetail["totalCount"])
		})
	}
}

// 消せるのは準備中だけ（公開したものはスターターセットから使われうるため）
func TestDeletePresetDeck_IsRejectedUnlessDraft(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published, _ := publishedPresetDeck(t, token, "公開-"+id)
	retired, _ := publishedPresetDeck(t, token, "使用不可-"+id)
	retired = ref(retirePresetDeck(t, token, retired))
	tests := []struct {
		name       string
		presetDeck map[string]any
	}{
		{name: "published", presetDeck: published},
		{name: "retired", presetDeck: retired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := deletePresetDeck(t, token, tt.presetDeck)

			require.Equal(t, "PresetDeckNotDraftError", result["__typename"])
		})
	}
}

// 公開はカードの構成を見ない。合計が 40 枚に届かないデッキも、使用不可のカードが入ったデッキも公開できる
func TestPublishPresetDeck_DoesNotCheckTheCards(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	short := registerPresetDeck(t, token, "少ない-"+id)
	shortFilled := setPresetDeckCardCounts(t, token, short, cardCount(registerPublishedCreature(t, token, "ドラゴン-"+id)["id"], 3))
	full, creatures := fullPresetDeck(t, token, "満杯-"+id)
	retiredCard := retireCard(t, token, creatures[0]["id"], creatures[0]["revision"])
	require.Equal(t, "RetireCardSuccess", retiredCard["__typename"])

	shortResult := publishPresetDeck(t, token, ref(shortFilled))
	fullResult := publishPresetDeck(t, token, full)

	require.Equal(t, "PublishPresetDeckSuccess", shortResult["__typename"])
	require.Equal(t, "PublishPresetDeckSuccess", fullResult["__typename"])
}

// 公開中の数に上限は無い。同じ状態への操作は変わらず、revision も進まない
func TestPublishPresetDeck_HasNoLimitAndSameStatusOperationsKeepRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	first, _ := fullPresetDeck(t, token, "一-"+id)
	second, _ := fullPresetDeck(t, token, "二-"+id)
	third, _ := fullPresetDeck(t, token, "三-"+id)
	draftRetire := retirePresetDeck(t, token, first)
	require.Equal(t, "InvalidPresetDeckStatusTransitionError", draftRetire["__typename"])

	firstPublished := publishPresetDeck(t, token, first)
	secondPublished := publishPresetDeck(t, token, second)
	thirdPublished := publishPresetDeck(t, token, third)
	samePublished := publishPresetDeck(t, token, ref(firstPublished))
	retired := retirePresetDeck(t, token, ref(firstPublished))
	sameRetired := retirePresetDeck(t, token, ref(retired))
	republished := publishPresetDeck(t, token, ref(retired))

	require.Equal(t, "PublishPresetDeckSuccess", firstPublished["__typename"])
	require.Equal(t, "PublishPresetDeckSuccess", secondPublished["__typename"])
	require.Equal(t, "PublishPresetDeckSuccess", thirdPublished["__typename"])
	require.Equal(t, firstPublished, samePublished)
	require.Equal(t, "RetirePresetDeckSuccess", retired["__typename"])
	require.NotEqual(t, firstPublished["revision"], retired["revision"])
	require.Equal(t, retired, sameRetired)
	require.Equal(t, "PublishPresetDeckSuccess", republished["__typename"])
	detail := waitPresetDeck(t, token, first["id"], republished["revision"])
	require.Equal(t, "PUBLISHED", detail["status"])
}

// 比べるのは操作の revision のタグだけ。枚数の変更は枚数と削除の操作の、状態の変更は状態と枚数の操作の revision を古くする
// （削除は今の状態から決まる「準備中でない」を先に返すので、公開の後の削除はここに入れない）
func TestPresetDeckMutations_ReturnRevisionConflictWhenPresetDeckChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	countsChanged := registerPresetDeck(t, token, "枚数-"+id)
	require.Equal(t, "SetPresetDeckCardCountsSuccess", setPresetDeckCardCounts(t, token, countsChanged, cardCount(cardID, 1))["__typename"])
	statusChanged := registerPresetDeck(t, token, "状態-"+id)
	require.Equal(t, "PublishPresetDeckSuccess", publishPresetDeck(t, token, statusChanged)["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "set_card_counts_after_counts", stale: countsChanged, mutation: setPresetDeckCardCountsMutation, field: "setPresetDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 2)}}},
		{name: "delete_after_counts", stale: countsChanged, mutation: deletePresetDeckMutation, field: "deletePresetDeck"},
		{name: "publish_after_status", stale: statusChanged, mutation: publishPresetDeckMutation, field: "publishPresetDeck"},
		{name: "retire_after_status", stale: statusChanged, mutation: retirePresetDeckMutation, field: "retirePresetDeck"},
		{name: "set_card_counts_after_status", stale: statusChanged, mutation: setPresetDeckCardCountsMutation, field: "setPresetDeckCardCounts", extra: map[string]any{"cards": []any{cardCount(cardID, 1)}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := presetDeckOperation(t, token, tt.mutation, tt.field, presetDeckInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 公開は枚数のタグを読まないので、枚数の変更で revision を古くしない
func TestPresetDeckMutations_CountsChangeDoesNotStalePublish(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	cardID := registerPublishedCreature(t, token, "ドラゴン-"+id)["id"]
	presetDeck := registerPresetDeck(t, token, "初心者-"+id)

	counted := setPresetDeckCardCounts(t, token, presetDeck, cardCount(cardID, 1))
	published := publishPresetDeck(t, token, presetDeck)

	require.Equal(t, "SetPresetDeckCardCountsSuccess", counted["__typename"])
	require.Equal(t, "PublishPresetDeckSuccess", published["__typename"])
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

func TestDeletePresetDeck_RemovesDraftPresetDeck(t *testing.T) {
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
	published := publishPresetDeck(t, token, presetDeck)

	require.Equal(t, "PresetDeckDeletedError", renamed["__typename"])
	require.Equal(t, "PresetDeckDeletedError", published["__typename"])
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
		{name: "publish_unknown", token: operators.Token(t), operation: publishPresetDeckMutation, field: "publishPresetDeck",
			variables: map[string]any{"input": unknown}, want: "PresetDeckNotFoundError"},
		{name: "retire_unknown", token: operators.Token(t), operation: retirePresetDeckMutation, field: "retirePresetDeck",
			variables: map[string]any{"input": unknown}, want: "PresetDeckNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: presetDecksListQuery, field: "presetDecks",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerPresetDeckMutation, field: "registerPresetDeck",
			variables: map[string]any{"input": map[string]any{"name": "初心者-" + testhelper.UniqueID(t)}}, want: "ForbiddenError"},
		{name: "publish_by_not_operator", token: notOperator, operation: publishPresetDeckMutation, field: "publishPresetDeck",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "retire_by_not_operator", token: notOperator, operation: retirePresetDeckMutation, field: "retirePresetDeck",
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
