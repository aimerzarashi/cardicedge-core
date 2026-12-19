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

const npcAvatarFields = `id name availability publication revision registeredAt updatedAt decks { id name availability publication } mindsets { id name availability publication }`

const npcAvatarQuery = `query ($id: UUID!) {
	npcAvatar(id: $id) {
		__typename
		... on NpcAvatar { ` + npcAvatarFields + ` }
	}
}`

const npcAvatarsListQuery = `query ($filter: NpcAvatarFilter, $first: Int, $after: String) {
	npcAvatars(filter: $filter, first: $first, after: $after) {
		__typename
		... on NpcAvatarConnection {
			edges { cursor node { ` + npcAvatarFields + ` } }
			pageInfo { hasNextPage }
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const npcAvatarErrorFields = `... on ValidationErrors { errors { __typename field ... on FieldTooLong { max } } }`

// 結果の union に ValidationErrors を含まない操作（削除・使用可否の変更）は、含む操作と同じ断片を書けない
func npcAvatarMutation(name, successFields string, withValidationErrors bool) string {
	errorFields := ""
	if withValidationErrors {
		errorFields = npcAvatarErrorFields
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
	registerNpcAvatarMutation           = npcAvatarMutation("registerNpcAvatar", "id revision", true)
	renameNpcAvatarMutation             = npcAvatarMutation("renameNpcAvatar", "id revision", true)
	setNpcAvatarDecksMutation           = npcAvatarMutation("setNpcAvatarDecks", "id revision", true)
	setNpcAvatarMindsetsMutation        = npcAvatarMutation("setNpcAvatarMindsets", "id revision", true)
	deleteNpcAvatarMutation             = npcAvatarMutation("deleteNpcAvatar", "id", false)
	changeNpcAvatarAvailabilityMutation = npcAvatarMutation("changeNpcAvatarAvailability", "id revision", false)
)

// 名前が 20 文字までで、UUID（36 文字）をそのまま付けられないため、先頭の 8 文字を使う
func npcAvatarUniqueID(t *testing.T) string {
	t.Helper()
	return testhelper.UniqueID(t)[:8]
}

func npcAvatarOperation(t *testing.T, token, mutation, field string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, mutation, map[string]any{"input": input}, field)
}

func registerNpcAvatar(t *testing.T, token, name string) map[string]any {
	t.Helper()
	result := npcAvatarOperation(t, token, registerNpcAvatarMutation, "registerNpcAvatar", map[string]any{"name": name})
	require.Equal(t, "RegisterNpcAvatarSuccess", result["__typename"])
	return result
}

func npcAvatarInput(npcAvatar map[string]any, extra map[string]any) map[string]any {
	input := map[string]any{"id": npcAvatar["id"], "revision": npcAvatar["revision"]}
	for k, v := range extra {
		input[k] = v
	}
	return input
}

func renameNpcAvatar(t *testing.T, token string, npcAvatar map[string]any, name string) map[string]any {
	t.Helper()
	return npcAvatarOperation(t, token, renameNpcAvatarMutation, "renameNpcAvatar", npcAvatarInput(npcAvatar, map[string]any{"name": name}))
}

// deckIds は必須（空でも [] を送る）
func setNpcAvatarDecks(t *testing.T, token string, npcAvatar map[string]any, deckIDs ...any) map[string]any {
	t.Helper()
	return npcAvatarOperation(t, token, setNpcAvatarDecksMutation, "setNpcAvatarDecks", npcAvatarInput(npcAvatar, map[string]any{"deckIds": append([]any{}, deckIDs...)}))
}

func setNpcAvatarMindsets(t *testing.T, token string, npcAvatar map[string]any, mindsetIDs ...any) map[string]any {
	t.Helper()
	return npcAvatarOperation(t, token, setNpcAvatarMindsetsMutation, "setNpcAvatarMindsets", npcAvatarInput(npcAvatar, map[string]any{"mindsetIds": append([]any{}, mindsetIDs...)}))
}

func changeNpcAvatarAvailability(t *testing.T, token string, npcAvatar map[string]any, availability string) map[string]any {
	t.Helper()
	return npcAvatarOperation(t, token, changeNpcAvatarAvailabilityMutation, "changeNpcAvatarAvailability", npcAvatarInput(npcAvatar, map[string]any{"availability": availability}))
}

func deleteNpcAvatar(t *testing.T, token string, npcAvatar map[string]any) map[string]any {
	t.Helper()
	return npcAvatarOperation(t, token, deleteNpcAvatarMutation, "deleteNpcAvatar", npcAvatarInput(npcAvatar, nil))
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitNpcAvatar(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var npcAvatar map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		npcAvatar, err = client.TryData(t.Context(), token, npcAvatarQuery, map[string]any{"id": id}, "npcAvatar")
		if assert.NoError(c, err) {
			assert.Equal(c, "NpcAvatar", npcAvatar["__typename"])
			assert.Equal(c, revision, npcAvatar["revision"])
		}
	})
	return npcAvatar
}

// 登録しただけの空の NPC のデッキ（割り当ては使用可だけを見るため、公開も中身も要らない）。投影されるまで待つ
func projectedNpcDeck(t *testing.T, token, name string) map[string]any {
	t.Helper()
	registered := registerNpcDeck(t, token, name)
	waitNpcDeck(t, token, registered["id"], registered["revision"])
	return registered
}

// 公開した、公開済みのデッキと思考パターンを 1 つずつ割り当てた NPC のアバター。投影されるまで待つ
func publishedNpcAvatar(t *testing.T, token, name string) map[string]any {
	t.Helper()
	deck, _ := publishedNpcDeck(t, token, "対戦用-"+name)
	mindset := publishedNpcMindset(t, token, name)
	decks := setNpcAvatarDecks(t, token, registerNpcAvatar(t, token, name), deck["id"])
	mindsets := setNpcAvatarMindsets(t, token, ref(decks), mindset["id"])
	published := requirePublished(t, token, "NPC_AVATAR", mindsets)
	waitNpcAvatar(t, token, published["id"], published["revision"])
	return published
}

func TestRegisterNpcAvatar_ListsUnpublishedNpcAvatarWithoutAssignments(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)

	registered := registerNpcAvatar(t, token, " 森の番人-"+id+" ")

	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, npcAvatarsListQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "npcAvatars")
		if assert.NoError(c, err) && assert.Len(c, connection["edges"], 1) {
			assert.Equal(c, registered["revision"], edgeNodes(connection)[0]["revision"])
		}
	})
	node := edgeNodes(connection)[0]
	require.Equal(t, registered["id"], node["id"])
	require.Equal(t, "森の番人-"+id, node["name"])
	require.Equal(t, "AVAILABLE", node["availability"])
	require.Equal(t, "UNPUBLISHED", node["publication"])
	require.Equal(t, node["registeredAt"], node["updatedAt"])
	require.Equal(t, []any{}, node["decks"])
	require.Equal(t, []any{}, node["mindsets"])
	detail := waitNpcAvatar(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestRegisterNpcAvatar_ReturnsFieldErrorForTooLongName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)

	result := npcAvatarOperation(t, token, registerNpcAvatarMutation, "registerNpcAvatar", map[string]any{"name": strings.Repeat("あ", 21)})

	require.Equal(t, "ValidationErrors", result["__typename"])
	require.Equal(t, []any{map[string]any{"__typename": "FieldTooLong", "field": "name", "max": float64(20)}}, result["errors"])
}

func TestNpcAvatars_FiltersByPublicationAndAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	registered := registerNpcAvatar(t, token, "名前-"+id)
	waitNpcAvatar(t, token, registered["id"], registered["revision"])

	unpublished := client.Data(t, token, npcAvatarsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"UNPUBLISHED"}, "availabilities": []any{"AVAILABLE"}}}, "npcAvatars")
	published := client.Data(t, token, npcAvatarsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"PUBLISHED", "CHANGED"}}}, "npcAvatars")
	unavailable := client.Data(t, token, npcAvatarsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "availabilities": []any{"UNAVAILABLE"}}}, "npcAvatars")
	empty := client.Data(t, token, npcAvatarsListQuery, map[string]any{"filter": map[string]any{"availabilities": []any{}, "publications": []any{}}}, "npcAvatars")

	require.Len(t, unpublished["edges"], 1)
	require.Empty(t, published["edges"])
	require.Empty(t, unavailable["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.availabilities"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.publications"},
	}}, empty)
}

func TestRenameNpcAvatar_ShowsNewNameAndFreesOldName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	npcAvatar := registerNpcAvatar(t, token, "森の番人-"+id)

	renamed := renameNpcAvatar(t, token, npcAvatar, "炎の剣士-"+id)

	require.Equal(t, "RenameNpcAvatarSuccess", renamed["__typename"])
	require.NotEqual(t, npcAvatar["revision"], renamed["revision"])
	require.Equal(t, "炎の剣士-"+id, waitNpcAvatar(t, token, npcAvatar["id"], renamed["revision"])["name"])
	registerNpcAvatar(t, token, "森の番人-"+id)
}

// 使用可なら、デッキと思考パターンが 1 つ以上あり、どれも使用可・公開済みであることを確かめる。使用不可なら確かめない。
// 理由は割り当ての種類ごとに分けて返す
func TestPublishNpcAvatar_RefusesUnmetConditionsOnlyWhenAvailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	deck := projectedNpcDeck(t, token, "デッキ-"+id)
	mindset := registerNpcMindset(t, token, "思考-"+id)
	npcAvatar := registerNpcAvatar(t, token, "森の番人-"+id)

	withoutAssignments := publishMaster(t, token, "NPC_AVATAR", npcAvatar)
	decks := setNpcAvatarDecks(t, token, npcAvatar, deck["id"])
	mindsets := setNpcAvatarMindsets(t, token, ref(decks), mindset["id"])
	require.Equal(t, "ChangeNpcMindsetAvailabilitySuccess", changeNpcMindsetAvailability(t, token, mindset, "UNAVAILABLE")["__typename"])
	withUnpublished := publishMaster(t, token, "NPC_AVATAR", mindsets)
	unavailable := changeNpcAvatarAvailability(t, token, ref(mindsets), "UNAVAILABLE")
	published := publishMaster(t, token, "NPC_AVATAR", unavailable)

	deckReference := map[string]any{"kind": "NPC_DECK", "id": deck["id"], "name": "デッキ-" + id}
	mindsetReference := map[string]any{"kind": "NPC_MINDSET", "id": mindset["id"], "name": "思考-" + id}
	require.Equal(t, map[string]any{"__typename": "MasterPublishRefused", "problems": []any{
		map[string]any{"__typename": "AssignmentMissingProblem", "kind": "NPC_DECK"},
		map[string]any{"__typename": "AssignmentMissingProblem", "kind": "NPC_MINDSET"},
	}}, withoutAssignments)
	require.Equal(t, map[string]any{"__typename": "MasterPublishRefused", "problems": []any{
		map[string]any{"__typename": "ReferencesUnpublishedProblem", "references": []any{deckReference}},
		map[string]any{"__typename": "ReferencesUnavailableProblem", "references": []any{mindsetReference}},
		map[string]any{"__typename": "ReferencesUnpublishedProblem", "references": []any{mindsetReference}},
	}}, withUnpublished)
	require.Equal(t, "MasterPublished", published["__typename"])
}

// 公開は中身が同じでも何度でもでき、使用可否の同じ値への変更は revision を進めない
func TestPublishNpcAvatar_CanBeRepeatedAndShowsChangedUntilRepublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedNpcAvatar(t, token, "公開-"+npcAvatarUniqueID(t))

	again := requirePublished(t, token, "NPC_AVATAR", published)
	againDetail := waitNpcAvatar(t, token, published["id"], again["revision"])
	unavailable := changeNpcAvatarAvailability(t, token, again, "UNAVAILABLE")
	same := changeNpcAvatarAvailability(t, token, ref(unavailable), "UNAVAILABLE")
	unavailableDetail := waitNpcAvatar(t, token, published["id"], unavailable["revision"])
	republished := requirePublished(t, token, "NPC_AVATAR", unavailable)
	republishedDetail := waitNpcAvatar(t, token, published["id"], republished["revision"])

	require.NotEqual(t, published["revision"], again["revision"])
	require.Equal(t, "PUBLISHED", againDetail["publication"])
	require.Equal(t, "ChangeNpcAvatarAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, unavailable, same)
	require.Equal(t, "UNAVAILABLE", unavailableDetail["availability"])
	require.Equal(t, "CHANGED", unavailableDetail["publication"])
	require.Equal(t, "UNAVAILABLE", republishedDetail["availability"])
	require.Equal(t, "PUBLISHED", republishedDetail["publication"])
}

// 名前は公開・使用可否によらず、すべての NPC のアバターの中で一意
func TestNpcAvatarName_IsUniqueAmongAllNpcAvatarsRegardlessOfStates(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	published := publishedNpcAvatar(t, token, "公開-"+id)
	unpublished := registerNpcAvatar(t, token, "未公開-"+id)

	sameAsPublished := npcAvatarOperation(t, token, registerNpcAvatarMutation, "registerNpcAvatar", map[string]any{"name": " 公開-" + id})
	renameToPublished := renameNpcAvatar(t, token, unpublished, "公開-"+id)
	unavailable := changeNpcAvatarAvailability(t, token, published, "UNAVAILABLE")
	sameAsUnavailable := npcAvatarOperation(t, token, registerNpcAvatarMutation, "registerNpcAvatar", map[string]any{"name": "公開-" + id})

	require.Equal(t, "NpcAvatarNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "NpcAvatarNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "ChangeNpcAvatarAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, "NpcAvatarNameAlreadyInUseError", sameAsUnavailable["__typename"])
}

// 名前と割り当ては公開した後も使用不可でも変えられ、公開したものは変更ありになる
func TestNpcAvatarEditing_IsAllowedWhenPublishedOrUnavailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	deck := projectedNpcDeck(t, token, "デッキ-"+id)
	mindset := publishedNpcMindset(t, token, "思考-"+id)
	published := publishedNpcAvatar(t, token, "公開-"+id)
	unavailable := ref(changeNpcAvatarAvailability(t, token, registerNpcAvatar(t, token, "使用不可-"+id), "UNAVAILABLE"))
	tests := []struct {
		name      string
		npcAvatar map[string]any
		want      string
	}{
		{name: "published", npcAvatar: published, want: "CHANGED"},
		{name: "unavailable", npcAvatar: unavailable, want: "UNPUBLISHED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renameNpcAvatar(t, token, tt.npcAvatar, "別名-"+tt.name[:3]+"-"+id)
			require.Equal(t, "RenameNpcAvatarSuccess", renamed["__typename"])
			decks := setNpcAvatarDecks(t, token, ref(renamed), deck["id"])
			require.Equal(t, "SetNpcAvatarDecksSuccess", decks["__typename"])

			mindsets := setNpcAvatarMindsets(t, token, ref(decks), mindset["id"])

			require.Equal(t, "SetNpcAvatarMindsetsSuccess", mindsets["__typename"])
			detail := waitNpcAvatar(t, token, tt.npcAvatar["id"], mindsets["revision"])
			require.Equal(t, "別名-"+tt.name[:3]+"-"+id, detail["name"])
			require.Equal(t, tt.want, detail["publication"])
			require.Equal(t, []any{map[string]any{"id": deck["id"], "name": "デッキ-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"}}, detail["decks"])
			require.Equal(t, []any{map[string]any{"id": mindset["id"], "name": "思考-" + id, "availability": "AVAILABLE", "publication": "PUBLISHED"}}, detail["mindsets"])
		})
	}
}

// 公開したことがあるものは、使用不可にしても消せない（スターターセットから使われうるため）
func TestDeleteNpcAvatar_IsRejectedOncePublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedNpcAvatar(t, token, "公開-"+npcAvatarUniqueID(t))

	whenPublished := deleteNpcAvatar(t, token, published)
	unavailable := changeNpcAvatarAvailability(t, token, published, "UNAVAILABLE")
	whenUnavailable := deleteNpcAvatar(t, token, ref(unavailable))

	require.Equal(t, "NpcAvatarAlreadyPublishedError", whenPublished["__typename"])
	require.Equal(t, "NpcAvatarAlreadyPublishedError", whenUnavailable["__typename"])
}

// 割り当ては渡した順で、並べ替えだけでは変わらず revision も進まない。渡さなかったものは外す
func TestSetNpcAvatarAssignments_ShowsGivenOrderAndReplacesThem(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	npcAvatar := registerNpcAvatar(t, token, "森の番人-"+id)
	firstDeck := projectedNpcDeck(t, token, "一つ目-"+id)
	secondDeck := projectedNpcDeck(t, token, "二つ目-"+id)
	firstMindset := publishedNpcMindset(t, token, "思考1-"+id)
	secondMindset := publishedNpcMindset(t, token, "思考2-"+id)

	decks := setNpcAvatarDecks(t, token, npcAvatar, secondDeck["id"], firstDeck["id"])
	sameDecks := setNpcAvatarDecks(t, token, ref(decks), firstDeck["id"], secondDeck["id"])
	mindsets := setNpcAvatarMindsets(t, token, ref(decks), secondMindset["id"], firstMindset["id"])
	sameMindsets := setNpcAvatarMindsets(t, token, ref(mindsets), firstMindset["id"], secondMindset["id"])

	require.Equal(t, "SetNpcAvatarDecksSuccess", decks["__typename"])
	require.Equal(t, decks, sameDecks)
	require.Equal(t, "SetNpcAvatarMindsetsSuccess", mindsets["__typename"])
	require.Equal(t, mindsets, sameMindsets)
	detail := waitNpcAvatar(t, token, npcAvatar["id"], mindsets["revision"])
	require.Equal(t, []any{
		map[string]any{"id": secondDeck["id"], "name": "二つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
		map[string]any{"id": firstDeck["id"], "name": "一つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
	}, detail["decks"])
	require.Equal(t, []any{
		map[string]any{"id": secondMindset["id"], "name": "思考2-" + id, "availability": "AVAILABLE", "publication": "PUBLISHED"},
		map[string]any{"id": firstMindset["id"], "name": "思考1-" + id, "availability": "AVAILABLE", "publication": "PUBLISHED"},
	}, detail["mindsets"])

	replacedDecks := setNpcAvatarDecks(t, token, ref(mindsets), firstDeck["id"])
	replacedMindsets := setNpcAvatarMindsets(t, token, ref(replacedDecks))

	replaced := waitNpcAvatar(t, token, npcAvatar["id"], replacedMindsets["revision"])
	require.Equal(t, []any{map[string]any{"id": firstDeck["id"], "name": "一つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"}}, replaced["decks"])
	require.Equal(t, []any{}, replaced["mindsets"])
}

// 新しく割り当てるものは使用可だけ（未公開でもよい）。誤りは位置を含む項目名で返し、どれか 1 つでも誤りがあれば何も変えない
func TestSetNpcAvatarAssignments_ReturnsFieldErrorPerAssignment(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	npcAvatar := registerNpcAvatar(t, token, "森の番人-"+id)
	deck := projectedNpcDeck(t, token, "使用可-"+id)
	unavailableDeck := changeNpcDeckAvailability(t, token, registerNpcDeck(t, token, "使用不可-"+id), "UNAVAILABLE")
	require.Equal(t, "ChangeNpcDeckAvailabilitySuccess", unavailableDeck["__typename"])
	mindset := publishedNpcMindset(t, token, "思考-"+id)
	unavailableMindset := changeNpcMindsetAvailability(t, token, registerNpcMindset(t, token, "使用不可-"+id), "UNAVAILABLE")
	require.Equal(t, "ChangeNpcMindsetAvailabilitySuccess", unavailableMindset["__typename"])
	tests := []struct {
		name string
		set  func() map[string]any
		want []any
	}{
		{name: "duplicated_deck", set: func() map[string]any { return setNpcAvatarDecks(t, token, npcAvatar, deck["id"], deck["id"]) },
			want: []any{map[string]any{"__typename": "FieldDuplicated", "field": "deckIds.1"}}},
		{name: "unknown_deck", set: func() map[string]any { return setNpcAvatarDecks(t, token, npcAvatar, uuid.NewString()) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "deckIds.0"}}},
		{name: "mindset_as_deck", set: func() map[string]any { return setNpcAvatarDecks(t, token, npcAvatar, mindset["id"]) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "deckIds.0"}}},
		{name: "unavailable_deck", set: func() map[string]any {
			return setNpcAvatarDecks(t, token, npcAvatar, deck["id"], unavailableDeck["id"])
		},
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "deckIds.1"}}},
		{name: "duplicated_mindset", set: func() map[string]any { return setNpcAvatarMindsets(t, token, npcAvatar, mindset["id"], mindset["id"]) },
			want: []any{map[string]any{"__typename": "FieldDuplicated", "field": "mindsetIds.1"}}},
		{name: "unknown_mindset", set: func() map[string]any { return setNpcAvatarMindsets(t, token, npcAvatar, uuid.NewString()) },
			want: []any{map[string]any{"__typename": "FieldNotFound", "field": "mindsetIds.0"}}},
		{name: "unavailable_mindset", set: func() map[string]any { return setNpcAvatarMindsets(t, token, npcAvatar, unavailableMindset["id"]) },
			want: []any{map[string]any{"__typename": "FieldUnavailable", "field": "mindsetIds.0"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.set()

			require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": tt.want}, result)
		})
	}
	require.Equal(t, []any{}, waitNpcAvatar(t, token, npcAvatar["id"], npcAvatar["revision"])["decks"])
}

// 使用可かを確かめるのは新しく割り当てるものだけで、割り当てた後に使用不可にしたものはそのまま残せる
func TestSetNpcAvatarDecks_KeepsAssignedDeckMadeUnavailableAfterAssignment(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	npcAvatar := registerNpcAvatar(t, token, "森の番人-"+id)
	deck := projectedNpcDeck(t, token, "一つ目-"+id)
	other := projectedNpcDeck(t, token, "二つ目-"+id)
	assigned := setNpcAvatarDecks(t, token, npcAvatar, deck["id"])
	require.Equal(t, "SetNpcAvatarDecksSuccess", assigned["__typename"])
	unavailable := changeNpcDeckAvailability(t, token, deck, "UNAVAILABLE")
	require.Equal(t, "ChangeNpcDeckAvailabilitySuccess", unavailable["__typename"])
	waitNpcDeck(t, token, unavailable["id"], unavailable["revision"])

	added := setNpcAvatarDecks(t, token, ref(assigned), deck["id"], other["id"])

	require.Equal(t, "SetNpcAvatarDecksSuccess", added["__typename"])
	require.Equal(t, []any{
		map[string]any{"id": deck["id"], "name": "一つ目-" + id, "availability": "UNAVAILABLE", "publication": "UNPUBLISHED"},
		map[string]any{"id": other["id"], "name": "二つ目-" + id, "availability": "AVAILABLE", "publication": "UNPUBLISHED"},
	}, waitNpcAvatar(t, token, npcAvatar["id"], added["revision"])["decks"])
}

// 比べるのは操作の revision のタグだけ。変更は、同じものを変える操作と、すべてを読む削除の revision を古くする
func TestNpcAvatarMutations_ReturnRevisionConflictWhenNpcAvatarChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	deck := projectedNpcDeck(t, token, "デッキ-"+id)
	mindset := publishedNpcMindset(t, token, "思考-"+id)
	nameChanged := registerNpcAvatar(t, token, "名前-"+id)
	require.Equal(t, "RenameNpcAvatarSuccess", renameNpcAvatar(t, token, nameChanged, "名前2-"+id)["__typename"])
	decksChanged := registerNpcAvatar(t, token, "デッキ-"+id)
	require.Equal(t, "SetNpcAvatarDecksSuccess", setNpcAvatarDecks(t, token, decksChanged, deck["id"])["__typename"])
	mindsetsChanged := registerNpcAvatar(t, token, "思考-"+id)
	require.Equal(t, "SetNpcAvatarMindsetsSuccess", setNpcAvatarMindsets(t, token, mindsetsChanged, mindset["id"])["__typename"])
	availabilityChanged := registerNpcAvatar(t, token, "使用可否-"+id)
	require.Equal(t, "ChangeNpcAvatarAvailabilitySuccess", changeNpcAvatarAvailability(t, token, availabilityChanged, "UNAVAILABLE")["__typename"])
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "rename_after_name", stale: nameChanged, mutation: renameNpcAvatarMutation, field: "renameNpcAvatar", extra: map[string]any{"name": "名前3-" + id}},
		{name: "delete_after_name", stale: nameChanged, mutation: deleteNpcAvatarMutation, field: "deleteNpcAvatar"},
		{name: "set_decks_after_decks", stale: decksChanged, mutation: setNpcAvatarDecksMutation, field: "setNpcAvatarDecks", extra: map[string]any{"deckIds": []any{}}},
		{name: "delete_after_decks", stale: decksChanged, mutation: deleteNpcAvatarMutation, field: "deleteNpcAvatar"},
		{name: "set_mindsets_after_mindsets", stale: mindsetsChanged, mutation: setNpcAvatarMindsetsMutation, field: "setNpcAvatarMindsets",
			extra: map[string]any{"mindsetIds": []any{}}},
		{name: "delete_after_mindsets", stale: mindsetsChanged, mutation: deleteNpcAvatarMutation, field: "deleteNpcAvatar"},
		{name: "change_availability_after_availability", stale: availabilityChanged, mutation: changeNpcAvatarAvailabilityMutation, field: "changeNpcAvatarAvailability", extra: map[string]any{"availability": "AVAILABLE"}},
		{name: "delete_after_availability", stale: availabilityChanged, mutation: deleteNpcAvatarMutation, field: "deleteNpcAvatar"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := npcAvatarOperation(t, token, tt.mutation, tt.field, npcAvatarInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前・デッキの割り当て・思考パターンの割り当て・使用可否は別の境界なので、互いの変更で revision を古くしない
func TestNpcAvatarMutations_DifferentBoundariesDoNotConflict(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	deck := projectedNpcDeck(t, token, "デッキ-"+id)
	mindset := publishedNpcMindset(t, token, "思考-"+id)
	npcAvatar := registerNpcAvatar(t, token, "森の番人-"+id)

	renamed := renameNpcAvatar(t, token, npcAvatar, "炎の剣士-"+id)
	decks := setNpcAvatarDecks(t, token, npcAvatar, deck["id"])
	mindsets := setNpcAvatarMindsets(t, token, npcAvatar, mindset["id"])
	availability := changeNpcAvatarAvailability(t, token, npcAvatar, "UNAVAILABLE")

	require.Equal(t, "RenameNpcAvatarSuccess", renamed["__typename"])
	require.Equal(t, "SetNpcAvatarDecksSuccess", decks["__typename"])
	require.Equal(t, "SetNpcAvatarMindsetsSuccess", mindsets["__typename"])
	require.Equal(t, "ChangeNpcAvatarAvailabilitySuccess", availability["__typename"])
}

func TestDeleteNpcAvatar_RemovesUnpublishedNpcAvatarAndFreesName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	name := "森の番人-" + id
	deck := projectedNpcDeck(t, token, "デッキ-"+id)
	npcAvatar := ref(setNpcAvatarDecks(t, token, registerNpcAvatar(t, token, name), deck["id"]))
	waitNpcAvatar(t, token, npcAvatar["id"], npcAvatar["revision"])

	deleted := deleteNpcAvatar(t, token, npcAvatar)

	require.Equal(t, map[string]any{"__typename": "DeleteNpcAvatarSuccess", "id": npcAvatar["id"]}, deleted)
	registerNpcAvatar(t, token, name)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		found, err := client.TryData(t.Context(), token, npcAvatarQuery, map[string]any{"id": npcAvatar["id"]}, "npcAvatar")
		if assert.NoError(c, err) {
			assert.Equal(c, "NpcAvatarNotFoundError", found["__typename"])
		}
	})
}

func TestNpcAvatarOperations_ReturnResultTypeWhenNotFoundOrNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}
	decks := map[string]any{"deckIds": []any{}}
	mindsets := map[string]any{"mindsetIds": []any{}}
	tests := []struct {
		name      string
		token     string
		operation string
		field     string
		variables map[string]any
		want      string
	}{
		{name: "detail_of_unknown", token: operators.Token(t), operation: npcAvatarQuery, field: "npcAvatar",
			variables: map[string]any{"id": uuid.NewString()}, want: "NpcAvatarNotFoundError"},
		{name: "rename_unknown", token: operators.Token(t), operation: renameNpcAvatarMutation, field: "renameNpcAvatar",
			variables: map[string]any{"input": npcAvatarInput(unknown, map[string]any{"name": "森の番人-" + npcAvatarUniqueID(t)})}, want: "NpcAvatarNotFoundError"},
		{name: "set_decks_unknown", token: operators.Token(t), operation: setNpcAvatarDecksMutation, field: "setNpcAvatarDecks",
			variables: map[string]any{"input": npcAvatarInput(unknown, decks)}, want: "NpcAvatarNotFoundError"},
		{name: "set_mindsets_unknown", token: operators.Token(t), operation: setNpcAvatarMindsetsMutation, field: "setNpcAvatarMindsets",
			variables: map[string]any{"input": npcAvatarInput(unknown, mindsets)}, want: "NpcAvatarNotFoundError"},
		{name: "delete_unknown", token: operators.Token(t), operation: deleteNpcAvatarMutation, field: "deleteNpcAvatar",
			variables: map[string]any{"input": unknown}, want: "NpcAvatarNotFoundError"},
		{name: "change_availability_unknown", token: operators.Token(t), operation: changeNpcAvatarAvailabilityMutation, field: "changeNpcAvatarAvailability",
			variables: map[string]any{"input": npcAvatarInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "NpcAvatarNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: npcAvatarsListQuery, field: "npcAvatars",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "detail_by_not_operator", token: notOperator, operation: npcAvatarQuery, field: "npcAvatar",
			variables: map[string]any{"id": uuid.NewString()}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerNpcAvatarMutation, field: "registerNpcAvatar",
			variables: map[string]any{"input": map[string]any{"name": "森の番人-" + npcAvatarUniqueID(t)}}, want: "ForbiddenError"},
		{name: "rename_by_not_operator", token: notOperator, operation: renameNpcAvatarMutation, field: "renameNpcAvatar",
			variables: map[string]any{"input": npcAvatarInput(unknown, map[string]any{"name": "森の番人"})}, want: "ForbiddenError"},
		{name: "set_decks_by_not_operator", token: notOperator, operation: setNpcAvatarDecksMutation, field: "setNpcAvatarDecks",
			variables: map[string]any{"input": npcAvatarInput(unknown, decks)}, want: "ForbiddenError"},
		{name: "set_mindsets_by_not_operator", token: notOperator, operation: setNpcAvatarMindsetsMutation, field: "setNpcAvatarMindsets",
			variables: map[string]any{"input": npcAvatarInput(unknown, mindsets)}, want: "ForbiddenError"},
		{name: "delete_by_not_operator", token: notOperator, operation: deleteNpcAvatarMutation, field: "deleteNpcAvatar",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "change_availability_by_not_operator", token: notOperator, operation: changeNpcAvatarAvailabilityMutation, field: "changeNpcAvatarAvailability",
			variables: map[string]any{"input": npcAvatarInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "ForbiddenError"},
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

// 削除した NPC のアバターへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す
func TestNpcAvatarMutations_ReturnDeletedErrorAfterDeletion(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := npcAvatarUniqueID(t)
	npcAvatar := registerNpcAvatar(t, token, "見習い-"+id)
	require.Equal(t, "DeleteNpcAvatarSuccess", deleteNpcAvatar(t, token, npcAvatar)["__typename"])

	renamed := renameNpcAvatar(t, token, npcAvatar, "番人-"+id)
	published := publishMaster(t, token, "NPC_AVATAR", npcAvatar)

	require.Equal(t, "NpcAvatarDeletedError", renamed["__typename"])
	require.Equal(t, "MasterNotFoundError", published["__typename"])
}
