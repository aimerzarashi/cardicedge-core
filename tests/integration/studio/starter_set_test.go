package studio_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const starterSetFields = `id name status revision registeredAt updatedAt unlockPresetDecks { id name status } unlockBoards { id name status } unlockNpcAvatars { id name status }`

const starterSetQuery = `query ($id: UUID!) {
	starterSet(id: $id) {
		__typename
		... on StarterSet { ` + starterSetFields + ` }
	}
}`

const starterSetsListQuery = `query ($filter: StarterSetFilter, $first: Int, $after: String) {
	starterSets(filter: $filter, first: $first, after: $after) {
		__typename
		... on StarterSetConnection {
			edges { cursor node { ` + starterSetFields + ` } }
			pageInfo { hasNextPage }
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const starterSetErrorFields = `... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } } }`

// 結果の union に ValidationErrors を含まない操作（削除・公開・使用不可）は、含む操作と同じ断片を書けない
func starterSetMutation(name, successFields string, withValidationErrors bool, extraFields string) string {
	errorFields := ""
	if withValidationErrors {
		errorFields = starterSetErrorFields
	}
	return `mutation ($input: ` + strings.ToUpper(name[:1]) + name[1:] + `Input!) {
	` + name + `(input: $input) {
		__typename
		... on ` + strings.ToUpper(name[:1]) + name[1:] + `Success { ` + successFields + ` }
		` + errorFields + `
		` + extraFields + `
	}
}`
}

var (
	registerStarterSetMutation             = starterSetMutation("registerStarterSet", "id revision", true, "")
	renameStarterSetMutation               = starterSetMutation("renameStarterSet", "id revision", true, "")
	setStarterSetUnlockPresetDecksMutation = starterSetMutation("setStarterSetUnlockPresetDecks", "id revision", true, "")
	setStarterSetUnlockBoardsMutation      = starterSetMutation("setStarterSetUnlockBoards", "id revision", true, "")
	setStarterSetUnlockNpcAvatarsMutation  = starterSetMutation("setStarterSetUnlockNpcAvatars", "id revision", true, "")
	deleteStarterSetMutation               = starterSetMutation("deleteStarterSet", "id", false, "")
	publishStarterSetMutation              = starterSetMutation("publishStarterSet", "id revision", false, "... on StarterSetLimitReachedError { max }")
	retireStarterSetMutation               = starterSetMutation("retireStarterSet", "id revision", false, "")
)

// 名前が 20 文字までで、UUID（36 文字）をそのまま付けられないため、先頭の 8 文字を使う
func starterSetUniqueID(t *testing.T) string {
	t.Helper()
	return testhelper.UniqueID(t)[:8]
}

func starterSetOperation(t *testing.T, token, mutation, field string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, mutation, map[string]any{"input": input}, field)
}

func registerStarterSet(t *testing.T, token, name string) map[string]any {
	t.Helper()
	result := starterSetOperation(t, token, registerStarterSetMutation, "registerStarterSet", map[string]any{"name": name})
	require.Equal(t, "RegisterStarterSetSuccess", result["__typename"])
	return result
}

func starterSetInput(starterSet map[string]any, extra map[string]any) map[string]any {
	input := map[string]any{"id": starterSet["id"], "revision": starterSet["revision"]}
	for k, v := range extra {
		input[k] = v
	}
	return input
}

func renameStarterSet(t *testing.T, token string, starterSet map[string]any, name string) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, renameStarterSetMutation, "renameStarterSet", starterSetInput(starterSet, map[string]any{"name": name}))
}

// unlockPresetDeckIds は必須（空でも [] を送る）
func setStarterSetUnlockPresetDecks(t *testing.T, token string, starterSet map[string]any, presetDeckIDs ...any) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, setStarterSetUnlockPresetDecksMutation, "setStarterSetUnlockPresetDecks",
		starterSetInput(starterSet, map[string]any{"unlockPresetDeckIds": append([]any{}, presetDeckIDs...)}))
}

func setStarterSetUnlockBoards(t *testing.T, token string, starterSet map[string]any, boardIDs ...any) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, setStarterSetUnlockBoardsMutation, "setStarterSetUnlockBoards",
		starterSetInput(starterSet, map[string]any{"unlockBoardIds": append([]any{}, boardIDs...)}))
}

func setStarterSetUnlockNpcAvatars(t *testing.T, token string, starterSet map[string]any, npcAvatarIDs ...any) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, setStarterSetUnlockNpcAvatarsMutation, "setStarterSetUnlockNpcAvatars",
		starterSetInput(starterSet, map[string]any{"unlockNpcAvatarIds": append([]any{}, npcAvatarIDs...)}))
}

func publishStarterSet(t *testing.T, token string, starterSet map[string]any) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, publishStarterSetMutation, "publishStarterSet", starterSetInput(starterSet, nil))
}

func retireStarterSet(t *testing.T, token string, starterSet map[string]any) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, retireStarterSetMutation, "retireStarterSet", starterSetInput(starterSet, nil))
}

func deleteStarterSet(t *testing.T, token string, starterSet map[string]any) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, deleteStarterSetMutation, "deleteStarterSet", starterSetInput(starterSet, nil))
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitStarterSet(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var starterSet map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		starterSet, err = client.TryData(t.Context(), token, starterSetQuery, map[string]any{"id": id}, "starterSet")
		if assert.NoError(c, err) {
			assert.Equal(c, "StarterSet", starterSet["__typename"])
			assert.Equal(c, revision, starterSet["revision"])
		}
	})
	return starterSet
}

// 公開中のスターターセットはゲーム全体で 1 つだけなので、公開するテストは並列にしない（並列のテストは、並列でないテストが
// すべて終わってから動く）。終わったら使用不可に戻し、次のテストが公開できるようにする
func retireStarterSetOnCleanup(t *testing.T, token string, starterSet map[string]any) {
	t.Helper()
	t.Cleanup(func() {
		// Cleanup が動くときには t.Context() が取り消されているため、取り消しを引き継がない context を使う
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 10*time.Second)
		defer cancel()
		// 詳細の状態で決めると、投影が公開に追いつく前の準備中を見て使用不可にし損ねる。状態を見ずに送り、詳細が古くて
		// 「先に変えられた」になる間は読み直して送り直す（準備中は状態の移り方の誤り、使用不可は変わらない操作で終わる）。
		// 投影が登録に追いつく前は見つからないので、そのときも読み直す（見つからないまま終えると、公開中のまま残り、
		// 後のテストの公開が上限に当たった）
		for ctx.Err() == nil {
			latest, err := client.TryData(ctx, token, starterSetQuery, map[string]any{"id": starterSet["id"]}, "starterSet")
			if err != nil {
				return
			}
			if latest["__typename"] == "StarterSetNotFoundError" {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			if latest["__typename"] != "StarterSet" {
				return
			}
			retired, err := client.TryData(ctx, token, retireStarterSetMutation, map[string]any{"input": ref(latest)}, "retireStarterSet")
			if err != nil || retired["__typename"] != "RevisionConflictError" {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
}

// 公開した空のプリセットデッキ（割り当てはデッキの中身を見ないため、カードを入れない）。投影されるまで待つ
func publishedEmptyPresetDeck(t *testing.T, token, name string) map[string]any {
	t.Helper()
	published := publishPresetDeck(t, token, registerPresetDeck(t, token, name))
	require.Equal(t, "PublishPresetDeckSuccess", published["__typename"])
	waitPresetDeck(t, token, published["id"], published["revision"])
	return ref(published)
}

// 公開した空のボード（公開に条件は無く、割り当てはレイアウトを見ない）。投影されるまで待つ
func publishedEmptyBoard(t *testing.T, token, name string) map[string]any {
	t.Helper()
	published := publishBoard(t, token, registerBoard(t, token, name))
	require.Equal(t, "PublishBoardSuccess", published["__typename"])
	waitBoard(t, token, published["id"], published["revision"])
	return ref(published)
}

// 公開した割り当ての無い NPC のアバター。投影されるまで待つ
func publishedEmptyNpcAvatar(t *testing.T, token, name string) map[string]any {
	t.Helper()
	published := publishNpcAvatar(t, token, registerNpcAvatar(t, token, name))
	require.Equal(t, "PublishNpcAvatarSuccess", published["__typename"])
	waitNpcAvatar(t, token, published["id"], published["revision"])
	return ref(published)
}

func TestRegisterStarterSet_ListsDraftStarterSetWithoutAssignments(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)

	registered := registerStarterSet(t, token, " 標準-"+id+" ")

	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, starterSetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "starterSets")
		if assert.NoError(c, err) && assert.Len(c, connection["edges"], 1) {
			assert.Equal(c, registered["revision"], edgeNodes(connection)[0]["revision"])
		}
	})
	node := edgeNodes(connection)[0]
	require.Equal(t, registered["id"], node["id"])
	require.Equal(t, "標準-"+id, node["name"])
	require.Equal(t, "DRAFT", node["status"])
	require.Equal(t, node["registeredAt"], node["updatedAt"])
	require.Equal(t, []any{}, node["unlockPresetDecks"])
	require.Equal(t, []any{}, node["unlockBoards"])
	require.Equal(t, []any{}, node["unlockNpcAvatars"])
	detail := waitStarterSet(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestRegisterStarterSet_ReturnsFieldErrorForTooLongName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	result := starterSetOperation(t, token, registerStarterSetMutation, "registerStarterSet", map[string]any{"name": strings.Repeat("あ", 21)})

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{map[string]any{"__typename": "FieldTooLong", "field": "name", "max": float64(20)}}, result["errors"])
}

func TestStarterSets_RejectsEmptyStatuses(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	empty := client.Data(t, token, starterSetsListQuery, map[string]any{"filter": map[string]any{"statuses": []string{}}}, "starterSets")

	require.Equal(t, "ValidationErrors", empty["__typename"])
}

func TestRenameStarterSet_ShowsNewNameAndFreesOldName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	starterSet := registerStarterSet(t, token, "標準-"+id)

	renamed := renameStarterSet(t, token, starterSet, "新標準-"+id)

	require.Equal(t, "RenameStarterSetSuccess", renamed["__typename"])
	require.NotEqual(t, starterSet["revision"], renamed["revision"])
	require.Equal(t, "新標準-"+id, waitStarterSet(t, token, starterSet["id"], renamed["revision"])["name"])
	registerStarterSet(t, token, "標準-"+id)
}

// 名前は状態によらず、すべてのスターターセットの中で一意
func TestStarterSetName_IsUniqueAmongAllStarterSets(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	registerStarterSet(t, token, "標準-"+id)
	other := registerStarterSet(t, token, "別-"+id)

	sameName := starterSetOperation(t, token, registerStarterSetMutation, "registerStarterSet", map[string]any{"name": " 標準-" + id})
	renameToUsed := renameStarterSet(t, token, other, "標準-"+id)

	require.Equal(t, "StarterSetNameAlreadyInUseError", sameName["__typename"])
	require.Equal(t, "StarterSetNameAlreadyInUseError", renameToUsed["__typename"])
}

// 割り当ては渡した順で、並べ替えだけでは変わらず revision も進まない。渡さなかったものは外す
func TestSetStarterSetAssignments_ShowsGivenOrderAndReplacesThem(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	starterSet := registerStarterSet(t, token, "標準-"+id)
	firstDeck := publishedEmptyPresetDeck(t, token, "一つ目-"+id)
	secondDeck := publishedEmptyPresetDeck(t, token, "二つ目-"+id)
	firstBoard := publishedEmptyBoard(t, token, "ボード一-"+id)
	secondBoard := publishedEmptyBoard(t, token, "ボード二-"+id)
	firstAvatar := publishedEmptyNpcAvatar(t, token, "一-"+id)
	secondAvatar := publishedEmptyNpcAvatar(t, token, "二-"+id)

	decks := setStarterSetUnlockPresetDecks(t, token, starterSet, secondDeck["id"], firstDeck["id"])
	sameDecks := setStarterSetUnlockPresetDecks(t, token, ref(decks), firstDeck["id"], secondDeck["id"])
	boards := setStarterSetUnlockBoards(t, token, ref(decks), secondBoard["id"], firstBoard["id"])
	sameBoards := setStarterSetUnlockBoards(t, token, ref(boards), firstBoard["id"], secondBoard["id"])
	avatars := setStarterSetUnlockNpcAvatars(t, token, ref(boards), secondAvatar["id"], firstAvatar["id"])
	sameAvatars := setStarterSetUnlockNpcAvatars(t, token, ref(avatars), firstAvatar["id"], secondAvatar["id"])

	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", decks["__typename"])
	require.Equal(t, decks, sameDecks)
	require.Equal(t, "SetStarterSetUnlockBoardsSuccess", boards["__typename"])
	require.Equal(t, boards, sameBoards)
	require.Equal(t, "SetStarterSetUnlockNpcAvatarsSuccess", avatars["__typename"])
	require.Equal(t, avatars, sameAvatars)
	detail := waitStarterSet(t, token, starterSet["id"], avatars["revision"])
	require.Equal(t, []any{
		map[string]any{"id": secondDeck["id"], "name": "二つ目-" + id, "status": "PUBLISHED"},
		map[string]any{"id": firstDeck["id"], "name": "一つ目-" + id, "status": "PUBLISHED"},
	}, detail["unlockPresetDecks"])
	require.Equal(t, []any{
		map[string]any{"id": secondBoard["id"], "name": "ボード二-" + id, "status": "PUBLISHED"},
		map[string]any{"id": firstBoard["id"], "name": "ボード一-" + id, "status": "PUBLISHED"},
	}, detail["unlockBoards"])
	require.Equal(t, []any{
		map[string]any{"id": secondAvatar["id"], "name": "二-" + id, "status": "PUBLISHED"},
		map[string]any{"id": firstAvatar["id"], "name": "一-" + id, "status": "PUBLISHED"},
	}, detail["unlockNpcAvatars"])

	replacedDecks := setStarterSetUnlockPresetDecks(t, token, ref(avatars), firstDeck["id"])
	replacedBoards := setStarterSetUnlockBoards(t, token, ref(replacedDecks))
	replacedAvatars := setStarterSetUnlockNpcAvatars(t, token, ref(replacedBoards), firstAvatar["id"])

	replaced := waitStarterSet(t, token, starterSet["id"], replacedAvatars["revision"])
	require.Equal(t, []any{map[string]any{"id": firstDeck["id"], "name": "一つ目-" + id, "status": "PUBLISHED"}}, replaced["unlockPresetDecks"])
	require.Equal(t, []any{}, replaced["unlockBoards"])
	require.Equal(t, []any{map[string]any{"id": firstAvatar["id"], "name": "一-" + id, "status": "PUBLISHED"}}, replaced["unlockNpcAvatars"])
}

// 新しく割り当てるものは公開中だけ。誤りは位置を含む項目名で返し、どれか 1 つでも誤りがあれば何も変えない
func TestSetStarterSetAssignments_ReturnsFieldErrorPerAssignment(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	starterSet := registerStarterSet(t, token, "標準-"+id)
	deck := publishedEmptyPresetDeck(t, token, "公開-"+id)
	draftDeck := registerPresetDeck(t, token, "準備中-"+id)
	retiredDeck := retirePresetDeck(t, token, publishedEmptyPresetDeck(t, token, "使用不可-"+id))
	require.Equal(t, "RetirePresetDeckSuccess", retiredDeck["__typename"])
	board := publishedEmptyBoard(t, token, "公開ボード-"+id)
	draftBoard := registerBoard(t, token, "準備中ボード-"+id)
	avatar := publishedEmptyNpcAvatar(t, token, "公開-"+id)
	draftAvatar := registerNpcAvatar(t, token, "準備中-"+id)
	tests := []struct {
		name string
		set  func() map[string]any
		want []any
	}{
		{name: "duplicated_deck", set: func() map[string]any {
			return setStarterSetUnlockPresetDecks(t, token, starterSet, deck["id"], deck["id"])
		},
			want: []any{map[string]any{"__typename": "FieldDuplicated", "field": "unlockPresetDeckIds.1"}}},
		{name: "unknown_deck", set: func() map[string]any { return setStarterSetUnlockPresetDecks(t, token, starterSet, uuid.NewString()) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "unlockPresetDeckIds.0"}}},
		{name: "board_as_deck", set: func() map[string]any { return setStarterSetUnlockPresetDecks(t, token, starterSet, board["id"]) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "unlockPresetDeckIds.0"}}},
		{name: "draft_deck", set: func() map[string]any {
			return setStarterSetUnlockPresetDecks(t, token, starterSet, draftDeck["id"], deck["id"])
		},
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "unlockPresetDeckIds.0"}}},
		{name: "retired_deck", set: func() map[string]any {
			return setStarterSetUnlockPresetDecks(t, token, starterSet, deck["id"], retiredDeck["id"])
		},
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "unlockPresetDeckIds.1"}}},
		{name: "deck_as_board", set: func() map[string]any { return setStarterSetUnlockBoards(t, token, starterSet, deck["id"]) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "unlockBoardIds.0"}}},
		{name: "draft_board", set: func() map[string]any {
			return setStarterSetUnlockBoards(t, token, starterSet, board["id"], draftBoard["id"])
		},
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "unlockBoardIds.1"}}},
		{name: "duplicated_npc_avatar", set: func() map[string]any {
			return setStarterSetUnlockNpcAvatars(t, token, starterSet, avatar["id"], avatar["id"])
		},
			want: []any{map[string]any{"__typename": "FieldDuplicated", "field": "unlockNpcAvatarIds.1"}}},
		{name: "unknown_npc_avatar", set: func() map[string]any { return setStarterSetUnlockNpcAvatars(t, token, starterSet, uuid.NewString()) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "unlockNpcAvatarIds.0"}}},
		{name: "draft_npc_avatar", set: func() map[string]any {
			return setStarterSetUnlockNpcAvatars(t, token, starterSet, avatar["id"], draftAvatar["id"])
		},
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "unlockNpcAvatarIds.1"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.set()

			require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": tt.want}, result)
		})
	}
	detail := waitStarterSet(t, token, starterSet["id"], starterSet["revision"])
	require.Equal(t, []any{}, detail["unlockPresetDecks"])
	require.Equal(t, []any{}, detail["unlockBoards"])
	require.Equal(t, []any{}, detail["unlockNpcAvatars"])
}

// 公開中かを確かめるのは新しく割り当てるものだけで、割り当てた後に使用不可にしたものはそのまま残せる
func TestSetStarterSetUnlockPresetDecks_KeepsAssignedDeckRetiredAfterAssignment(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	starterSet := registerStarterSet(t, token, "標準-"+id)
	deck := publishedEmptyPresetDeck(t, token, "一つ目-"+id)
	other := publishedEmptyPresetDeck(t, token, "二つ目-"+id)
	assigned := setStarterSetUnlockPresetDecks(t, token, starterSet, deck["id"])
	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", assigned["__typename"])
	retired := retirePresetDeck(t, token, deck)
	require.Equal(t, "RetirePresetDeckSuccess", retired["__typename"])
	waitPresetDeck(t, token, retired["id"], retired["revision"])

	added := setStarterSetUnlockPresetDecks(t, token, ref(assigned), deck["id"], other["id"])

	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", added["__typename"])
	require.Equal(t, []any{
		map[string]any{"id": deck["id"], "name": "一つ目-" + id, "status": "RETIRED"},
		map[string]any{"id": other["id"], "name": "二つ目-" + id, "status": "PUBLISHED"},
	}, waitStarterSet(t, token, starterSet["id"], added["revision"])["unlockPresetDecks"])
}

// 公開に中身の条件は無く、割り当てが無くても公開できる（core#227 の決定 H）。同じ状態への操作は変わらず、revision も進まない
func TestPublishStarterSet_PublishesRetiresAndPublishesAgainWithoutAssignments(t *testing.T) {
	token := operators.Token(t)
	starterSet := registerStarterSet(t, token, "標準-"+starterSetUniqueID(t))
	retireStarterSetOnCleanup(t, token, starterSet)
	draftRetire := retireStarterSet(t, token, starterSet)
	require.Equal(t, "InvalidStarterSetStatusTransitionError", draftRetire["__typename"])

	published := publishStarterSet(t, token, starterSet)
	again := publishStarterSet(t, token, ref(published))
	retired := retireStarterSet(t, token, ref(published))
	sameRetired := retireStarterSet(t, token, ref(retired))
	republished := publishStarterSet(t, token, ref(retired))

	require.Equal(t, "PublishStarterSetSuccess", published["__typename"])
	require.Equal(t, published, again)
	require.Equal(t, "RetireStarterSetSuccess", retired["__typename"])
	require.NotEqual(t, published["revision"], retired["revision"])
	require.Equal(t, retired, sameRetired)
	require.Equal(t, "PublishStarterSetSuccess", republished["__typename"])
	require.Equal(t, "PUBLISHED", waitStarterSet(t, token, starterSet["id"], republished["revision"])["status"])
}

// 公開中は同時に 1 つだけ。2 つ目の公開は上限のエラー（上限の値つき）で、今のセットを使用不可にすると公開できる（core#227 の決定 J）
func TestPublishStarterSet_ReturnsLimitReachedWhileAnotherIsPublished(t *testing.T) {
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	first := registerStarterSet(t, token, "一-"+id)
	second := registerStarterSet(t, token, "二-"+id)
	retireStarterSetOnCleanup(t, token, first)
	retireStarterSetOnCleanup(t, token, second)

	firstPublished := publishStarterSet(t, token, first)
	limitReached := publishStarterSet(t, token, second)
	retired := retireStarterSet(t, token, ref(firstPublished))
	secondPublished := publishStarterSet(t, token, second)
	republishLimit := publishStarterSet(t, token, ref(retired))

	require.Equal(t, "PublishStarterSetSuccess", firstPublished["__typename"])
	require.Equal(t, map[string]any{"__typename": "StarterSetLimitReachedError", "max": float64(1)}, limitReached)
	require.Equal(t, "RetireStarterSetSuccess", retired["__typename"])
	require.Equal(t, "PublishStarterSetSuccess", secondPublished["__typename"])
	require.Equal(t, map[string]any{"__typename": "StarterSetLimitReachedError", "max": float64(1)}, republishLimit)
	require.Equal(t, "PUBLISHED", waitStarterSet(t, token, second["id"], secondPublished["revision"])["status"])
}

// 名前と割り当ては状態によらず変えられる（core#227 の決定 D）。公開中のものと使用不可のものを 1 つずつ作るため並列にしない
func TestStarterSetEditing_IsAllowedInAnyStatus(t *testing.T) {
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	deck := publishedEmptyPresetDeck(t, token, "デッキ-"+id)
	board := publishedEmptyBoard(t, token, "ボード-"+id)
	avatar := publishedEmptyNpcAvatar(t, token, "NPC-"+id)
	retiredSet := registerStarterSet(t, token, "使用不可-"+id)
	retireStarterSetOnCleanup(t, token, retiredSet)
	retired := ref(retireStarterSet(t, token, ref(publishStarterSet(t, token, retiredSet))))
	require.NotNil(t, retired["revision"])
	publishedSet := registerStarterSet(t, token, "公開-"+id)
	retireStarterSetOnCleanup(t, token, publishedSet)
	published := ref(publishStarterSet(t, token, publishedSet))
	require.NotNil(t, published["revision"])
	tests := []struct {
		name       string
		starterSet map[string]any
	}{
		{name: "published", starterSet: published},
		{name: "retired", starterSet: retired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renameStarterSet(t, token, tt.starterSet, "別名-"+tt.name[:3]+"-"+id)
			require.Equal(t, "RenameStarterSetSuccess", renamed["__typename"])
			decks := setStarterSetUnlockPresetDecks(t, token, ref(renamed), deck["id"])
			require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", decks["__typename"])
			boards := setStarterSetUnlockBoards(t, token, ref(decks), board["id"])
			require.Equal(t, "SetStarterSetUnlockBoardsSuccess", boards["__typename"])

			avatars := setStarterSetUnlockNpcAvatars(t, token, ref(boards), avatar["id"])

			require.Equal(t, "SetStarterSetUnlockNpcAvatarsSuccess", avatars["__typename"])
			detail := waitStarterSet(t, token, tt.starterSet["id"], avatars["revision"])
			require.Equal(t, "別名-"+tt.name[:3]+"-"+id, detail["name"])
			require.Equal(t, []any{map[string]any{"id": deck["id"], "name": "デッキ-" + id, "status": "PUBLISHED"}}, detail["unlockPresetDecks"])
			require.Equal(t, []any{map[string]any{"id": board["id"], "name": "ボード-" + id, "status": "PUBLISHED"}}, detail["unlockBoards"])
			require.Equal(t, []any{map[string]any{"id": avatar["id"], "name": "NPC-" + id, "status": "PUBLISHED"}}, detail["unlockNpcAvatars"])
		})
	}
}

// 消せるのは準備中だけ。公開中のものを作るため並列にしない
func TestDeleteStarterSet_IsRejectedUnlessDraft(t *testing.T) {
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	retiredSet := registerStarterSet(t, token, "使用不可-"+id)
	retireStarterSetOnCleanup(t, token, retiredSet)
	retired := ref(retireStarterSet(t, token, ref(publishStarterSet(t, token, retiredSet))))
	publishedSet := registerStarterSet(t, token, "公開-"+id)
	retireStarterSetOnCleanup(t, token, publishedSet)
	published := ref(publishStarterSet(t, token, publishedSet))
	tests := []struct {
		name       string
		starterSet map[string]any
	}{
		{name: "published", starterSet: published},
		{name: "retired", starterSet: retired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := deleteStarterSet(t, token, tt.starterSet)

			require.Equal(t, "StarterSetNotDraftError", result["__typename"])
		})
	}
}

// 比べるのは操作が読むタグだけ。名前・3 つの割り当ての変更は、同じタグの操作と削除の revision を古くし、
// 状態の変更は、自分のライフサイクルのタグも読む公開・使用不可と割り当ての revision を古くする。
// 状態を変えるため並列にしない
func TestStarterSetMutations_ReturnRevisionConflictWhenStarterSetChangedAfterRevision(t *testing.T) {
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	deck := publishedEmptyPresetDeck(t, token, "デッキ-"+id)
	board := publishedEmptyBoard(t, token, "ボード-"+id)
	avatar := publishedEmptyNpcAvatar(t, token, "NPC-"+id)
	nameChanged := registerStarterSet(t, token, "名前-"+id)
	require.Equal(t, "RenameStarterSetSuccess", renameStarterSet(t, token, nameChanged, "名前2-"+id)["__typename"])
	decksChanged := registerStarterSet(t, token, "デッキ-"+id)
	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", setStarterSetUnlockPresetDecks(t, token, decksChanged, deck["id"])["__typename"])
	boardsChanged := registerStarterSet(t, token, "ボード-"+id)
	require.Equal(t, "SetStarterSetUnlockBoardsSuccess", setStarterSetUnlockBoards(t, token, boardsChanged, board["id"])["__typename"])
	avatarsChanged := registerStarterSet(t, token, "NPC-"+id)
	require.Equal(t, "SetStarterSetUnlockNpcAvatarsSuccess", setStarterSetUnlockNpcAvatars(t, token, avatarsChanged, avatar["id"])["__typename"])
	statusChanged := registerStarterSet(t, token, "状態-"+id)
	retireStarterSetOnCleanup(t, token, statusChanged)
	require.Equal(t, "PublishStarterSetSuccess", publishStarterSet(t, token, statusChanged)["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "rename_after_name", stale: nameChanged, mutation: renameStarterSetMutation, field: "renameStarterSet", extra: map[string]any{"name": "名前3-" + id}},
		{name: "delete_after_name", stale: nameChanged, mutation: deleteStarterSetMutation, field: "deleteStarterSet"},
		{name: "set_unlock_preset_decks_after_unlock_preset_decks", stale: decksChanged, mutation: setStarterSetUnlockPresetDecksMutation, field: "setStarterSetUnlockPresetDecks",
			extra: map[string]any{"unlockPresetDeckIds": []any{}}},
		{name: "delete_after_unlock_preset_decks", stale: decksChanged, mutation: deleteStarterSetMutation, field: "deleteStarterSet"},
		{name: "set_unlock_boards_after_unlock_boards", stale: boardsChanged, mutation: setStarterSetUnlockBoardsMutation, field: "setStarterSetUnlockBoards",
			extra: map[string]any{"unlockBoardIds": []any{}}},
		{name: "delete_after_unlock_boards", stale: boardsChanged, mutation: deleteStarterSetMutation, field: "deleteStarterSet"},
		{name: "set_unlock_npc_avatars_after_unlock_npc_avatars", stale: avatarsChanged, mutation: setStarterSetUnlockNpcAvatarsMutation,
			field: "setStarterSetUnlockNpcAvatars", extra: map[string]any{"unlockNpcAvatarIds": []any{}}},
		{name: "delete_after_unlock_npc_avatars", stale: avatarsChanged, mutation: deleteStarterSetMutation, field: "deleteStarterSet"},
		{name: "publish_after_status", stale: statusChanged, mutation: publishStarterSetMutation, field: "publishStarterSet"},
		{name: "retire_after_status", stale: statusChanged, mutation: retireStarterSetMutation, field: "retireStarterSet"},
		{name: "set_unlock_preset_decks_after_status", stale: statusChanged, mutation: setStarterSetUnlockPresetDecksMutation, field: "setStarterSetUnlockPresetDecks",
			extra: map[string]any{"unlockPresetDeckIds": []any{}}},
		{name: "set_unlock_boards_after_status", stale: statusChanged, mutation: setStarterSetUnlockBoardsMutation, field: "setStarterSetUnlockBoards",
			extra: map[string]any{"unlockBoardIds": []any{}}},
		{name: "set_unlock_npc_avatars_after_status", stale: statusChanged, mutation: setStarterSetUnlockNpcAvatarsMutation,
			field: "setStarterSetUnlockNpcAvatars", extra: map[string]any{"unlockNpcAvatarIds": []any{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := starterSetOperation(t, token, tt.mutation, tt.field, starterSetInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前・3 つの割り当て・状態は別の境界なので、互いの変更で revision を古くしない（core#227 の決定 C）。公開するため並列にしない
func TestStarterSetMutations_DifferentBoundariesDoNotConflict(t *testing.T) {
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	deck := publishedEmptyPresetDeck(t, token, "デッキ-"+id)
	board := publishedEmptyBoard(t, token, "ボード-"+id)
	avatar := publishedEmptyNpcAvatar(t, token, "NPC-"+id)
	starterSet := registerStarterSet(t, token, "標準-"+id)
	retireStarterSetOnCleanup(t, token, starterSet)

	renamed := renameStarterSet(t, token, starterSet, "新標準-"+id)
	decks := setStarterSetUnlockPresetDecks(t, token, starterSet, deck["id"])
	boards := setStarterSetUnlockBoards(t, token, starterSet, board["id"])
	avatars := setStarterSetUnlockNpcAvatars(t, token, starterSet, avatar["id"])
	published := publishStarterSet(t, token, starterSet)

	require.Equal(t, "RenameStarterSetSuccess", renamed["__typename"])
	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", decks["__typename"])
	require.Equal(t, "SetStarterSetUnlockBoardsSuccess", boards["__typename"])
	require.Equal(t, "SetStarterSetUnlockNpcAvatarsSuccess", avatars["__typename"])
	require.Equal(t, "PublishStarterSetSuccess", published["__typename"])
	waitStarterSet(t, token, starterSet["id"], published["revision"])
}

func TestDeleteStarterSet_RemovesDraftStarterSetAndFreesName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	name := "標準-" + id
	deck := publishedEmptyPresetDeck(t, token, "デッキ-"+id)
	starterSet := ref(setStarterSetUnlockPresetDecks(t, token, registerStarterSet(t, token, name), deck["id"]))
	waitStarterSet(t, token, starterSet["id"], starterSet["revision"])

	deleted := deleteStarterSet(t, token, starterSet)

	require.Equal(t, map[string]any{"__typename": "DeleteStarterSetSuccess", "id": starterSet["id"]}, deleted)
	registerStarterSet(t, token, name)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		found, err := client.TryData(t.Context(), token, starterSetQuery, map[string]any{"id": starterSet["id"]}, "starterSet")
		if assert.NoError(c, err) {
			assert.Equal(c, "StarterSetNotFoundError", found["__typename"])
		}
	})
}

func TestStarterSetOperations_ReturnResultTypeWhenNotFoundOrNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}
	unlockPresetDecks := map[string]any{"unlockPresetDeckIds": []any{}}
	boards := map[string]any{"unlockBoardIds": []any{}}
	npcAvatars := map[string]any{"unlockNpcAvatarIds": []any{}}
	tests := []struct {
		name      string
		token     string
		operation string
		field     string
		variables map[string]any
		want      string
	}{
		{name: "detail_of_unknown", token: operators.Token(t), operation: starterSetQuery, field: "starterSet",
			variables: map[string]any{"id": uuid.NewString()}, want: "StarterSetNotFoundError"},
		{name: "rename_unknown", token: operators.Token(t), operation: renameStarterSetMutation, field: "renameStarterSet",
			variables: map[string]any{"input": starterSetInput(unknown, map[string]any{"name": "標準-" + starterSetUniqueID(t)})}, want: "StarterSetNotFoundError"},
		{name: "set_unlock_preset_decks_unknown", token: operators.Token(t), operation: setStarterSetUnlockPresetDecksMutation, field: "setStarterSetUnlockPresetDecks",
			variables: map[string]any{"input": starterSetInput(unknown, unlockPresetDecks)}, want: "StarterSetNotFoundError"},
		{name: "set_unlock_boards_unknown", token: operators.Token(t), operation: setStarterSetUnlockBoardsMutation, field: "setStarterSetUnlockBoards",
			variables: map[string]any{"input": starterSetInput(unknown, boards)}, want: "StarterSetNotFoundError"},
		{name: "set_unlock_npc_avatars_unknown", token: operators.Token(t), operation: setStarterSetUnlockNpcAvatarsMutation, field: "setStarterSetUnlockNpcAvatars",
			variables: map[string]any{"input": starterSetInput(unknown, npcAvatars)}, want: "StarterSetNotFoundError"},
		{name: "delete_unknown", token: operators.Token(t), operation: deleteStarterSetMutation, field: "deleteStarterSet",
			variables: map[string]any{"input": unknown}, want: "StarterSetNotFoundError"},
		{name: "publish_unknown", token: operators.Token(t), operation: publishStarterSetMutation, field: "publishStarterSet",
			variables: map[string]any{"input": unknown}, want: "StarterSetNotFoundError"},
		{name: "retire_unknown", token: operators.Token(t), operation: retireStarterSetMutation, field: "retireStarterSet",
			variables: map[string]any{"input": unknown}, want: "StarterSetNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: starterSetsListQuery, field: "starterSets",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "detail_by_not_operator", token: notOperator, operation: starterSetQuery, field: "starterSet",
			variables: map[string]any{"id": uuid.NewString()}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerStarterSetMutation, field: "registerStarterSet",
			variables: map[string]any{"input": map[string]any{"name": "標準-" + starterSetUniqueID(t)}}, want: "ForbiddenError"},
		{name: "rename_by_not_operator", token: notOperator, operation: renameStarterSetMutation, field: "renameStarterSet",
			variables: map[string]any{"input": starterSetInput(unknown, map[string]any{"name": "標準"})}, want: "ForbiddenError"},
		{name: "set_unlock_preset_decks_by_not_operator", token: notOperator, operation: setStarterSetUnlockPresetDecksMutation, field: "setStarterSetUnlockPresetDecks",
			variables: map[string]any{"input": starterSetInput(unknown, unlockPresetDecks)}, want: "ForbiddenError"},
		{name: "set_unlock_boards_by_not_operator", token: notOperator, operation: setStarterSetUnlockBoardsMutation, field: "setStarterSetUnlockBoards",
			variables: map[string]any{"input": starterSetInput(unknown, boards)}, want: "ForbiddenError"},
		{name: "set_unlock_npc_avatars_by_not_operator", token: notOperator, operation: setStarterSetUnlockNpcAvatarsMutation, field: "setStarterSetUnlockNpcAvatars",
			variables: map[string]any{"input": starterSetInput(unknown, npcAvatars)}, want: "ForbiddenError"},
		{name: "delete_by_not_operator", token: notOperator, operation: deleteStarterSetMutation, field: "deleteStarterSet",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "publish_by_not_operator", token: notOperator, operation: publishStarterSetMutation, field: "publishStarterSet",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "retire_by_not_operator", token: notOperator, operation: retireStarterSetMutation, field: "retireStarterSet",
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

// 削除したスターターセットへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す。
// 公開の枠を使わないよう、公開の代わりに削除し直す
func TestStarterSetMutations_ReturnDeletedErrorAfterDeletion(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	starterSet := registerStarterSet(t, token, "基本-"+id)
	require.Equal(t, "DeleteStarterSetSuccess", deleteStarterSet(t, token, starterSet)["__typename"])

	renamed := renameStarterSet(t, token, starterSet, "応用-"+id)
	deletedAgain := deleteStarterSet(t, token, starterSet)

	require.Equal(t, "StarterSetDeletedError", renamed["__typename"])
	require.Equal(t, "StarterSetDeletedError", deletedAgain["__typename"])
}
