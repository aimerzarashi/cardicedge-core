package studio_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const starterSetFields = `id name availability publication revision registeredAt updatedAt unlockPresetDecks { id name availability publication } unlockBoards { id name availability publication } unlockNpcAvatars { id name availability publication }`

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

// 結果の union に ValidationErrors を含まない操作（削除・使用可否の変更）は、含む操作と同じ断片を書けない
func starterSetMutation(name, successFields string, withValidationErrors bool) string {
	errorFields := ""
	if withValidationErrors {
		errorFields = starterSetErrorFields
	}
	return `mutation ($input: ` + strings.ToUpper(name[:1]) + name[1:] + `Input!) {
	` + name + `(input: $input) {
		__typename
		... on ` + strings.ToUpper(name[:1]) + name[1:] + `Success { ` + successFields + ` }
		` + errorFields + `
	}
}`
}

var (
	registerStarterSetMutation             = starterSetMutation("registerStarterSet", "id revision", true)
	renameStarterSetMutation               = starterSetMutation("renameStarterSet", "id revision", true)
	setStarterSetUnlockPresetDecksMutation = starterSetMutation("setStarterSetUnlockPresetDecks", "id revision", true)
	setStarterSetUnlockBoardsMutation      = starterSetMutation("setStarterSetUnlockBoards", "id revision", true)
	setStarterSetUnlockNpcAvatarsMutation  = starterSetMutation("setStarterSetUnlockNpcAvatars", "id revision", true)
	deleteStarterSetMutation               = starterSetMutation("deleteStarterSet", "id", false)
	changeStarterSetAvailabilityMutation   = starterSetMutation("changeStarterSetAvailability", "id revision", false)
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

func changeStarterSetAvailability(t *testing.T, token string, starterSet map[string]any, availability string) map[string]any {
	t.Helper()
	return starterSetOperation(t, token, changeStarterSetAvailabilityMutation, "changeStarterSetAvailability", starterSetInput(starterSet, map[string]any{"availability": availability}))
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

// 登録しただけの空のプリセットデッキ（割り当ては使用可だけを見るため、公開も中身も要らない）。投影されるまで待つ
func projectedPresetDeck(t *testing.T, token, name string) map[string]any {
	t.Helper()
	registered := registerPresetDeck(t, token, name)
	waitPresetDeck(t, token, registered["id"], registered["revision"])
	return registered
}

// 登録しただけの空のボード。投影されるまで待つ
func projectedBoard(t *testing.T, token, name string) map[string]any {
	t.Helper()
	registered := registerBoard(t, token, name)
	waitBoard(t, token, registered["id"], registered["revision"])
	return registered
}

// 登録しただけの、割り当ての無い NPC のアバター。投影されるまで待つ
func projectedNpcAvatar(t *testing.T, token, name string) map[string]any {
	t.Helper()
	registered := registerNpcAvatar(t, token, name)
	waitNpcAvatar(t, token, registered["id"], registered["revision"])
	return registered
}

// 公開した、公開済みのプリセットデッキを 1 つ割り当てたスターターセット。投影されるまで待つ
func publishedStarterSet(t *testing.T, token, name string) map[string]any {
	t.Helper()
	deck, _ := publishedPresetDeck(t, token, "配る-"+name)
	decks := setStarterSetUnlockPresetDecks(t, token, registerStarterSet(t, token, name), deck["id"])
	published := requirePublished(t, token, "STARTER_SET", decks)
	waitStarterSet(t, token, published["id"], published["revision"])
	return published
}

func TestRegisterStarterSet_ListsUnpublishedStarterSetWithoutAssignments(t *testing.T) {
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
	require.Equal(t, "AVAILABLE", node["availability"])
	require.Equal(t, "UNPUBLISHED", node["publication"])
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

func TestStarterSets_FiltersByPublicationAndAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	registered := registerStarterSet(t, token, "名前-"+id)
	waitStarterSet(t, token, registered["id"], registered["revision"])

	unpublished := client.Data(t, token, starterSetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"UNPUBLISHED"}, "availabilities": []any{"AVAILABLE"}}}, "starterSets")
	published := client.Data(t, token, starterSetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"PUBLISHED", "CHANGED"}}}, "starterSets")
	unavailable := client.Data(t, token, starterSetsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "availabilities": []any{"UNAVAILABLE"}}}, "starterSets")
	empty := client.Data(t, token, starterSetsListQuery, map[string]any{"filter": map[string]any{"availabilities": []any{}, "publications": []any{}}}, "starterSets")

	require.Len(t, unpublished["edges"], 1)
	require.Empty(t, published["edges"])
	require.Empty(t, unavailable["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.availabilities"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.publications"},
	}}, empty)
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

// 名前は公開・使用可否によらず、すべてのスターターセットの中で一意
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
	firstDeck := projectedPresetDeck(t, token, "一つ目-"+id)
	secondDeck := projectedPresetDeck(t, token, "二つ目-"+id)
	firstBoard := projectedBoard(t, token, "ボード一-"+id)
	secondBoard := projectedBoard(t, token, "ボード二-"+id)
	firstAvatar := projectedNpcAvatar(t, token, "一-"+id)
	secondAvatar := projectedNpcAvatar(t, token, "二-"+id)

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
		map[string]any{"id": secondDeck["id"], "name": "二つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
		map[string]any{"id": firstDeck["id"], "name": "一つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
	}, detail["unlockPresetDecks"])
	require.Equal(t, []any{
		map[string]any{"id": secondBoard["id"], "name": "ボード二-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
		map[string]any{"id": firstBoard["id"], "name": "ボード一-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
	}, detail["unlockBoards"])
	require.Equal(t, []any{
		map[string]any{"id": secondAvatar["id"], "name": "二-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
		map[string]any{"id": firstAvatar["id"], "name": "一-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
	}, detail["unlockNpcAvatars"])

	replacedDecks := setStarterSetUnlockPresetDecks(t, token, ref(avatars), firstDeck["id"])
	replacedBoards := setStarterSetUnlockBoards(t, token, ref(replacedDecks))
	replacedAvatars := setStarterSetUnlockNpcAvatars(t, token, ref(replacedBoards), firstAvatar["id"])

	replaced := waitStarterSet(t, token, starterSet["id"], replacedAvatars["revision"])
	require.Equal(t, []any{map[string]any{"id": firstDeck["id"], "name": "一つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"}}, replaced["unlockPresetDecks"])
	require.Equal(t, []any{}, replaced["unlockBoards"])
	require.Equal(t, []any{map[string]any{"id": firstAvatar["id"], "name": "一-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"}}, replaced["unlockNpcAvatars"])
}

// 新しく割り当てるものは使用可だけ（未公開でもよい）。誤りは位置を含む項目名で返し、どれか 1 つでも誤りがあれば何も変えない
func TestSetStarterSetAssignments_ReturnsFieldErrorPerAssignment(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	starterSet := registerStarterSet(t, token, "標準-"+id)
	deck := projectedPresetDeck(t, token, "使用可-"+id)
	unavailableDeck := changePresetDeckAvailability(t, token, registerPresetDeck(t, token, "使用不可-"+id), "UNAVAILABLE")
	require.Equal(t, "ChangePresetDeckAvailabilitySuccess", unavailableDeck["__typename"])
	board := projectedBoard(t, token, "使用可ボード-"+id)
	unavailableBoard := changeBoardAvailability(t, token, registerBoard(t, token, "使用不可ボード-"+id), "UNAVAILABLE")
	require.Equal(t, "ChangeBoardAvailabilitySuccess", unavailableBoard["__typename"])
	avatar := projectedNpcAvatar(t, token, "使用可-"+id)
	unavailableAvatar := changeNpcAvatarAvailability(t, token, registerNpcAvatar(t, token, "使用不可-"+id), "UNAVAILABLE")
	require.Equal(t, "ChangeNpcAvatarAvailabilitySuccess", unavailableAvatar["__typename"])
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
		{name: "unavailable_deck", set: func() map[string]any {
			return setStarterSetUnlockPresetDecks(t, token, starterSet, deck["id"], unavailableDeck["id"])
		},
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "unlockPresetDeckIds.1"}}},
		{name: "deck_as_board", set: func() map[string]any { return setStarterSetUnlockBoards(t, token, starterSet, deck["id"]) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "unlockBoardIds.0"}}},
		{name: "unavailable_board", set: func() map[string]any {
			return setStarterSetUnlockBoards(t, token, starterSet, board["id"], unavailableBoard["id"])
		},
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "unlockBoardIds.1"}}},
		{name: "duplicated_npc_avatar", set: func() map[string]any {
			return setStarterSetUnlockNpcAvatars(t, token, starterSet, avatar["id"], avatar["id"])
		},
			want: []any{map[string]any{"__typename": "FieldDuplicated", "field": "unlockNpcAvatarIds.1"}}},
		{name: "unknown_npc_avatar", set: func() map[string]any { return setStarterSetUnlockNpcAvatars(t, token, starterSet, uuid.NewString()) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "unlockNpcAvatarIds.0"}}},
		{name: "unavailable_npc_avatar", set: func() map[string]any {
			return setStarterSetUnlockNpcAvatars(t, token, starterSet, avatar["id"], unavailableAvatar["id"])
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

// 使用可かを確かめるのは新しく割り当てるものだけで、割り当てた後に使用不可にしたものはそのまま残せる
func TestSetStarterSetUnlockPresetDecks_KeepsAssignedDeckMadeUnavailableAfterAssignment(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	starterSet := registerStarterSet(t, token, "標準-"+id)
	deck := projectedPresetDeck(t, token, "一つ目-"+id)
	other := projectedPresetDeck(t, token, "二つ目-"+id)
	assigned := setStarterSetUnlockPresetDecks(t, token, starterSet, deck["id"])
	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", assigned["__typename"])
	unavailable := changePresetDeckAvailability(t, token, deck, "UNAVAILABLE")
	require.Equal(t, "ChangePresetDeckAvailabilitySuccess", unavailable["__typename"])
	waitPresetDeck(t, token, unavailable["id"], unavailable["revision"])

	added := setStarterSetUnlockPresetDecks(t, token, ref(assigned), deck["id"], other["id"])

	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", added["__typename"])
	require.Equal(t, []any{
		map[string]any{"id": deck["id"], "name": "一つ目-" + id, "availability": "UNAVAILABLE", "publication": "UNPUBLISHED"},
		map[string]any{"id": other["id"], "name": "二つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
	}, waitStarterSet(t, token, starterSet["id"], added["revision"])["unlockPresetDecks"])
}

// 公開は中身が同じでも何度でもでき、使用可否の同じ値への変更は revision を進めない
func TestPublishStarterSet_CanBeRepeatedAndShowsChangedUntilRepublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedStarterSet(t, token, "公開-"+starterSetUniqueID(t))

	again := requirePublished(t, token, "STARTER_SET", published)
	againDetail := waitStarterSet(t, token, published["id"], again["revision"])
	unavailable := changeStarterSetAvailability(t, token, again, "UNAVAILABLE")
	same := changeStarterSetAvailability(t, token, ref(unavailable), "UNAVAILABLE")
	unavailableDetail := waitStarterSet(t, token, published["id"], unavailable["revision"])
	republished := requirePublished(t, token, "STARTER_SET", unavailable)
	republishedDetail := waitStarterSet(t, token, published["id"], republished["revision"])

	require.NotEqual(t, published["revision"], again["revision"])
	require.Equal(t, "PUBLISHED", againDetail["publication"])
	require.Equal(t, "ChangeStarterSetAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, unavailable, same)
	require.Equal(t, "UNAVAILABLE", unavailableDetail["availability"])
	require.Equal(t, "CHANGED", unavailableDetail["publication"])
	require.Equal(t, "UNAVAILABLE", republishedDetail["availability"])
	require.Equal(t, "PUBLISHED", republishedDetail["publication"])
}

// 使用可なら、プリセットデッキが 1 つ以上あり、割り当てたものがどれも使用可・公開済みであることを確かめる。使用不可なら確かめない。
// 理由は割り当ての種類ごとに分けて返す
func TestPublishStarterSet_RefusesUnmetConditionsOnlyWhenAvailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	board := projectedBoard(t, token, "ボード-"+id)
	avatar := projectedNpcAvatar(t, token, "NPC-"+id)
	boards := setStarterSetUnlockBoards(t, token, registerStarterSet(t, token, "標準-"+id), board["id"])
	avatars := setStarterSetUnlockNpcAvatars(t, token, ref(boards), avatar["id"])
	require.Equal(t, "ChangeBoardAvailabilitySuccess", changeBoardAvailability(t, token, board, "UNAVAILABLE")["__typename"])

	refused := publishMaster(t, token, "STARTER_SET", avatars)
	unavailable := changeStarterSetAvailability(t, token, ref(avatars), "UNAVAILABLE")
	published := publishMaster(t, token, "STARTER_SET", unavailable)

	boardReference := map[string]any{"kind": "BOARD", "id": board["id"], "name": "ボード-" + id}
	avatarReference := map[string]any{"kind": "NPC_AVATAR", "id": avatar["id"], "name": "NPC-" + id}
	require.Equal(t, map[string]any{"__typename": "MasterPublishRefused", "problems": []any{
		map[string]any{"__typename": "AssignmentMissingProblem", "kind": "PRESET_DECK"},
		map[string]any{"__typename": "ReferencesUnavailableProblem", "references": []any{boardReference}},
		map[string]any{"__typename": "ReferencesUnpublishedProblem", "references": []any{boardReference}},
		map[string]any{"__typename": "ReferencesUnpublishedProblem", "references": []any{avatarReference}},
	}}, refused)
	require.Equal(t, "MasterPublished", published["__typename"])
}

// 同時に公開できる数に上限は無い（どれを配るかは game が決める）
func TestPublishStarterSet_AllowsManyAtOnce(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)

	first := publishedStarterSet(t, token, "一-"+id)
	second := publishedStarterSet(t, token, "二-"+id)

	require.Equal(t, "PUBLISHED", waitStarterSet(t, token, first["id"], first["revision"])["publication"])
	require.Equal(t, "PUBLISHED", waitStarterSet(t, token, second["id"], second["revision"])["publication"])
}

// 名前と割り当ては公開した後も使用不可でも変えられ、公開したものは変更ありになる
func TestStarterSetEditing_IsAllowedWhenPublishedOrUnavailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	deck := projectedPresetDeck(t, token, "デッキ-"+id)
	board := projectedBoard(t, token, "ボード-"+id)
	avatar := projectedNpcAvatar(t, token, "NPC-"+id)
	published := publishedStarterSet(t, token, "公開-"+id)
	unavailable := ref(changeStarterSetAvailability(t, token, registerStarterSet(t, token, "使用不可-"+id), "UNAVAILABLE"))
	tests := []struct {
		name       string
		starterSet map[string]any
		want       string
	}{
		{name: "published", starterSet: published, want: "CHANGED"},
		{name: "unavailable", starterSet: unavailable, want: "UNPUBLISHED"},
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
			require.Equal(t, tt.want, detail["publication"])
			require.Equal(t, []any{map[string]any{"id": deck["id"], "name": "デッキ-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"}}, detail["unlockPresetDecks"])
			require.Equal(t, []any{map[string]any{"id": board["id"], "name": "ボード-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"}}, detail["unlockBoards"])
			require.Equal(t, []any{map[string]any{"id": avatar["id"], "name": "NPC-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"}}, detail["unlockNpcAvatars"])
		})
	}
}

// 公開したことがあるものは、使用不可にしても消せない（game から使われうるため）
func TestDeleteStarterSet_IsRejectedOncePublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedStarterSet(t, token, "公開-"+starterSetUniqueID(t))

	whenPublished := deleteStarterSet(t, token, published)
	unavailable := changeStarterSetAvailability(t, token, published, "UNAVAILABLE")
	whenUnavailable := deleteStarterSet(t, token, ref(unavailable))

	require.Equal(t, "StarterSetAlreadyPublishedError", whenPublished["__typename"])
	require.Equal(t, "StarterSetAlreadyPublishedError", whenUnavailable["__typename"])
}

// 比べるのは操作の revision のタグだけ。変更は、同じものを変える操作と、すべてを読む削除の revision を古くする
func TestStarterSetMutations_ReturnRevisionConflictWhenStarterSetChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	deck := projectedPresetDeck(t, token, "デッキ-"+id)
	board := projectedBoard(t, token, "ボード-"+id)
	avatar := projectedNpcAvatar(t, token, "NPC-"+id)
	nameChanged := registerStarterSet(t, token, "名前-"+id)
	require.Equal(t, "RenameStarterSetSuccess", renameStarterSet(t, token, nameChanged, "名前2-"+id)["__typename"])
	decksChanged := registerStarterSet(t, token, "デッキ-"+id)
	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", setStarterSetUnlockPresetDecks(t, token, decksChanged, deck["id"])["__typename"])
	boardsChanged := registerStarterSet(t, token, "ボード-"+id)
	require.Equal(t, "SetStarterSetUnlockBoardsSuccess", setStarterSetUnlockBoards(t, token, boardsChanged, board["id"])["__typename"])
	avatarsChanged := registerStarterSet(t, token, "NPC-"+id)
	require.Equal(t, "SetStarterSetUnlockNpcAvatarsSuccess", setStarterSetUnlockNpcAvatars(t, token, avatarsChanged, avatar["id"])["__typename"])
	availabilityChanged := registerStarterSet(t, token, "使用可否-"+id)
	require.Equal(t, "ChangeStarterSetAvailabilitySuccess", changeStarterSetAvailability(t, token, availabilityChanged, "UNAVAILABLE")["__typename"])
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
		{name: "change_availability_after_availability", stale: availabilityChanged, mutation: changeStarterSetAvailabilityMutation, field: "changeStarterSetAvailability", extra: map[string]any{"availability": "AVAILABLE"}},
		{name: "delete_after_availability", stale: availabilityChanged, mutation: deleteStarterSetMutation, field: "deleteStarterSet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := starterSetOperation(t, token, tt.mutation, tt.field, starterSetInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前・3 つの割り当て・使用可否は別の境界なので、互いの変更で revision を古くしない
func TestStarterSetMutations_DifferentBoundariesDoNotConflict(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	deck := projectedPresetDeck(t, token, "デッキ-"+id)
	board := projectedBoard(t, token, "ボード-"+id)
	avatar := projectedNpcAvatar(t, token, "NPC-"+id)
	starterSet := registerStarterSet(t, token, "標準-"+id)

	renamed := renameStarterSet(t, token, starterSet, "新標準-"+id)
	decks := setStarterSetUnlockPresetDecks(t, token, starterSet, deck["id"])
	boards := setStarterSetUnlockBoards(t, token, starterSet, board["id"])
	avatars := setStarterSetUnlockNpcAvatars(t, token, starterSet, avatar["id"])
	availability := changeStarterSetAvailability(t, token, starterSet, "UNAVAILABLE")

	require.Equal(t, "RenameStarterSetSuccess", renamed["__typename"])
	require.Equal(t, "SetStarterSetUnlockPresetDecksSuccess", decks["__typename"])
	require.Equal(t, "SetStarterSetUnlockBoardsSuccess", boards["__typename"])
	require.Equal(t, "SetStarterSetUnlockNpcAvatarsSuccess", avatars["__typename"])
	require.Equal(t, "ChangeStarterSetAvailabilitySuccess", availability["__typename"])
}

func TestDeleteStarterSet_RemovesUnpublishedStarterSetAndFreesName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := starterSetUniqueID(t)
	name := "標準-" + id
	deck := projectedPresetDeck(t, token, "デッキ-"+id)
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
		{name: "change_availability_unknown", token: operators.Token(t), operation: changeStarterSetAvailabilityMutation, field: "changeStarterSetAvailability",
			variables: map[string]any{"input": starterSetInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "StarterSetNotFoundError"},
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
		{name: "change_availability_by_not_operator", token: notOperator, operation: changeStarterSetAvailabilityMutation, field: "changeStarterSetAvailability",
			variables: map[string]any{"input": starterSetInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "ForbiddenError"},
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

// 削除したスターターセットへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す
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
