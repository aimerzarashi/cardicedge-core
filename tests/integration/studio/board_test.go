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

const boardFields = `id name availability publication width height revision registeredAt updatedAt
	sizeRange { min max }
	defaultRules { targetMagic startingMagic lapBonus checkpointBonus roundLimit diceMin diceMax baseLandValue lapBonusPerTerritory }
	tileCounts { land base checkpoint fire earth water wind neutral multi warp bridge sanctuary shrine prophecyShop cardShop }
	publishProblems { __typename message ... on BaseCountProblem { positions { x y } } ... on UnreachableTilesProblem { positions { x y } } ... on UnpairedTilesProblem { positions { x y } } }
	tiles { __typename x y ... on LandTile { element } }
	connections { a { x y } b { x y } }
	pairs { a { x y } b { x y } }`

const boardQuery = `query ($id: UUID!) {
	board(id: $id) {
		__typename
		... on Board { ` + boardFields + ` }
	}
}`

const boardsListQuery = `query ($filter: BoardFilter, $first: Int, $after: String) {
	boards(filter: $filter, first: $first, after: $after) {
		__typename
		... on BoardsConnection {
			edges { cursor node { ` + boardFields + ` } }
			pageInfo { hasNextPage }
		}
		... on ValidationErrors { errors { __typename field } }
	}
}`

const boardErrorFields = `... on ValidationErrors { errors { __typename field ... on FieldOutOfRange { min max } ... on FieldTooSmall { min } ... on FieldNotGreaterThan { than } } }`

const registerBoardMutation = `mutation ($input: RegisterBoardInput!) {
	registerBoard(input: $input) {
		__typename
		... on RegisterBoardSuccess { id revision }
		` + boardErrorFields + `
	}
}`

const renameBoardMutation = `mutation ($input: RenameBoardInput!) {
	renameBoard(input: $input) {
		__typename
		... on RenameBoardSuccess { id revision }
		` + boardErrorFields + `
	}
}`

const changeBoardLayoutMutation = `mutation ($input: ChangeBoardLayoutInput!) {
	changeBoardLayout(input: $input) {
		__typename
		... on ChangeBoardLayoutSuccess { id revision }
		` + boardErrorFields + `
	}
}`

const changeBoardDefaultRulesMutation = `mutation ($input: ChangeBoardDefaultRulesInput!) {
	changeBoardDefaultRules(input: $input) {
		__typename
		... on ChangeBoardDefaultRulesSuccess { id revision }
		` + boardErrorFields + `
	}
}`

const checkBoardLayoutQuery = `query ($input: CheckBoardLayoutInput!) {
	checkBoardLayout(input: $input) {
		__typename
		... on CheckBoardLayoutSuccess { publishProblems { __typename message ... on BaseCountProblem { positions { x y } } ... on UnreachableTilesProblem { positions { x y } } ... on UnpairedTilesProblem { positions { x y } } } }
		` + boardErrorFields + `
	}
}`

const deleteBoardMutation = `mutation ($input: DeleteBoardInput!) {
	deleteBoard(input: $input) {
		__typename
		... on DeleteBoardSuccess { id }
	}
}`

const changeBoardAvailabilityMutation = `mutation ($input: ChangeBoardAvailabilityInput!) {
	changeBoardAvailability(input: $input) {
		__typename
		... on ChangeBoardAvailabilitySuccess { id revision }
	}
}`

func boardOperation(t *testing.T, token, mutation, field string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, mutation, map[string]any{"input": input}, field)
}

func registerBoard(t *testing.T, token, name string) map[string]any {
	t.Helper()
	result := boardOperation(t, token, registerBoardMutation, "registerBoard", map[string]any{"name": name})
	require.Equal(t, "RegisterBoardSuccess", result["__typename"])
	return result
}

func boardInput(board map[string]any, extra map[string]any) map[string]any {
	input := map[string]any{"id": board["id"], "revision": board["revision"]}
	for k, v := range extra {
		input[k] = v
	}
	return input
}

func renameBoard(t *testing.T, token string, board map[string]any, name string) map[string]any {
	t.Helper()
	return boardOperation(t, token, renameBoardMutation, "renameBoard", boardInput(board, map[string]any{"name": name}))
}

func changeBoardDefaultRules(t *testing.T, token string, board map[string]any, rules map[string]any) map[string]any {
	t.Helper()
	return boardOperation(t, token, changeBoardDefaultRulesMutation, "changeBoardDefaultRules", boardInput(board, rules))
}

func changeBoardAvailability(t *testing.T, token string, board map[string]any, availability string) map[string]any {
	t.Helper()
	return boardOperation(t, token, changeBoardAvailabilityMutation, "changeBoardAvailability", boardInput(board, map[string]any{"availability": availability}))
}

func deleteBoard(t *testing.T, token string, board map[string]any) map[string]any {
	t.Helper()
	return boardOperation(t, token, deleteBoardMutation, "deleteBoard", boardInput(board, nil))
}

// 土地には火属性を付ける（属性を確かめないテストで使う）
func boardTile(x, y int, kind string) map[string]any {
	if kind == "LAND" {
		return boardTileWithElement(x, y, kind, "FIRE")
	}
	return map[string]any{strings.ToLower(kind): map[string]any{"x": x, "y": y}}
}

func boardTileWithElement(x, y int, kind, element string) map[string]any {
	return map[string]any{strings.ToLower(kind): map[string]any{"x": x, "y": y, "element": element}}
}

func boardConnection(ax, ay, bx, by int) map[string]any {
	return map[string]any{"a": map[string]any{"x": ax, "y": ay}, "b": map[string]any{"x": bx, "y": by}}
}

func boardPair(ax, ay, bx, by int) map[string]any {
	return boardConnection(ax, ay, bx, by)
}

func changeBoardLayout(t *testing.T, token string, board map[string]any, width, height int, tiles, connections []map[string]any) map[string]any {
	t.Helper()
	return changeBoardLayoutWithPairs(t, token, board, width, height, tiles, connections, nil)
}

func changeBoardLayoutWithPairs(t *testing.T, token string, board map[string]any, width, height int, tiles, connections, pairs []map[string]any) map[string]any {
	t.Helper()
	// nil のスライスは JSON の null になり、必須のリストの入力の誤りになるため、空のリストにする
	if tiles == nil {
		tiles = []map[string]any{}
	}
	if connections == nil {
		connections = []map[string]any{}
	}
	if pairs == nil {
		pairs = []map[string]any{}
	}
	return boardOperation(t, token, changeBoardLayoutMutation, "changeBoardLayout",
		boardInput(board, map[string]any{"width": width, "height": height, "tiles": tiles, "connections": connections, "pairs": pairs}))
}

// 拠点 → 土地 → チェックポイントが横に並ぶ、公開の条件を満たす 3×3 を入れる
func changePublishableLayout(t *testing.T, token string, board map[string]any) map[string]any {
	t.Helper()
	return changeBoardLayout(t, token, board, 3, 3,
		[]map[string]any{boardTile(0, 0, "BASE"), boardTile(1, 0, "LAND"), boardTile(2, 0, "CHECKPOINT")},
		[]map[string]any{boardConnection(0, 0, 1, 0), boardConnection(1, 0, 2, 0)})
}

// 公開した、公開の条件を満たすボード。投影されるまで待つ
func publishedBoard(t *testing.T, token, name string) map[string]any {
	t.Helper()
	published := requirePublished(t, token, "BOARD", changePublishableLayout(t, token, registerBoard(t, token, name)))
	waitBoard(t, token, published["id"], published["revision"])
	return published
}

// 投影されるまで待ち、revision が操作の結果の revision になった詳細を返す
func waitBoard(t *testing.T, token string, id, revision any) map[string]any {
	t.Helper()
	var board map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		board, err = client.TryData(t.Context(), token, boardQuery, map[string]any{"id": id}, "board")
		if assert.NoError(c, err) {
			assert.Equal(c, "Board", board["__typename"])
			assert.Equal(c, revision, board["revision"])
		}
	})
	return board
}

// 幅・高さに選べる範囲は、レイアウトを変えるときに core が確かめる「デフォルト」の studio_rule の範囲（既定は 1〜32）
func TestRegisterBoard_ListsUnpublishedBoardOfDefaultSize(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)

	registered := registerBoard(t, token, " 草原-"+id+" ")

	var connection map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var err error
		connection, err = client.TryData(t.Context(), token, boardsListQuery, map[string]any{"filter": map[string]any{"nameContains": id}}, "boards")
		if assert.NoError(c, err) && assert.Len(c, connection["edges"], 1) {
			assert.Equal(c, registered["revision"], edgeNodes(connection)[0]["revision"])
		}
	})
	node := edgeNodes(connection)[0]
	require.Equal(t, registered["id"], node["id"])
	require.Equal(t, "草原-"+id, node["name"])
	require.Equal(t, "AVAILABLE", node["availability"])
	require.Equal(t, "UNPUBLISHED", node["publication"])
	require.EqualValues(t, 8, node["width"])
	require.EqualValues(t, 8, node["height"])
	require.Equal(t, map[string]any{"min": float64(1), "max": float64(32)}, node["sizeRange"])
	require.Empty(t, node["tiles"])
	require.Empty(t, node["connections"])
	require.Empty(t, node["pairs"])
	require.Equal(t, map[string]any{"targetMagic": float64(8000), "startingMagic": float64(600), "lapBonus": float64(300), "checkpointBonus": float64(100), "roundLimit": float64(30), "diceMin": float64(1), "diceMax": float64(6), "baseLandValue": float64(100), "lapBonusPerTerritory": float64(20)}, node["defaultRules"])
	require.Equal(t, map[string]any{"land": float64(0), "base": float64(0), "checkpoint": float64(0), "fire": float64(0), "earth": float64(0), "water": float64(0), "wind": float64(0), "neutral": float64(0), "multi": float64(0), "warp": float64(0), "bridge": float64(0), "sanctuary": float64(0), "shrine": float64(0), "prophecyShop": float64(0), "cardShop": float64(0)}, node["tileCounts"])
	require.Equal(t, node["registeredAt"], node["updatedAt"])
	detail := waitBoard(t, token, registered["id"], registered["revision"])
	delete(detail, "__typename")
	require.Equal(t, node, detail)
}

func TestBoards_FiltersByPublicationAndAvailability(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	registered := registerBoard(t, token, "名前-"+id)
	waitBoard(t, token, registered["id"], registered["revision"])

	unpublished := client.Data(t, token, boardsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"UNPUBLISHED"}, "availabilities": []any{"AVAILABLE"}}}, "boards")
	published := client.Data(t, token, boardsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "publications": []any{"PUBLISHED", "CHANGED"}}}, "boards")
	unavailable := client.Data(t, token, boardsListQuery, map[string]any{"filter": map[string]any{"nameContains": id, "availabilities": []any{"UNAVAILABLE"}}}, "boards")
	empty := client.Data(t, token, boardsListQuery, map[string]any{"filter": map[string]any{"availabilities": []any{}, "publications": []any{}}}, "boards")

	require.Len(t, unpublished["edges"], 1)
	require.Empty(t, published["edges"])
	require.Empty(t, unavailable["edges"])
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldRequired", "field": "filter.availabilities"},
		map[string]any{"__typename": "FieldRequired", "field": "filter.publications"},
	}}, empty)
}

func TestChangeBoardLayout_ShowsWholeLayoutAndReplacesIt(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))

	changed := changeBoardLayout(t, token, board, 3, 2,
		[]map[string]any{boardTileWithElement(2, 1, "LAND", "MULTI"), boardTile(0, 0, "BASE"), boardTile(1, 0, "CHECKPOINT")},
		[]map[string]any{boardConnection(1, 0, 0, 0)})

	require.Equal(t, "ChangeBoardLayoutSuccess", changed["__typename"])
	detail := waitBoard(t, token, changed["id"], changed["revision"])
	require.EqualValues(t, 3, detail["width"])
	require.EqualValues(t, 2, detail["height"])
	require.Equal(t, []any{
		map[string]any{"__typename": "BaseTile", "x": float64(0), "y": float64(0)},
		map[string]any{"__typename": "CheckpointTile", "x": float64(1), "y": float64(0)},
		map[string]any{"__typename": "LandTile", "x": float64(2), "y": float64(1), "element": "MULTI"},
	}, detail["tiles"])
	require.Equal(t, []any{map[string]any{
		"a": map[string]any{"x": float64(0), "y": float64(0)}, "b": map[string]any{"x": float64(1), "y": float64(0)},
	}}, detail["connections"])
	require.Equal(t, map[string]any{"land": float64(1), "base": float64(1), "checkpoint": float64(1), "fire": float64(0), "earth": float64(0), "water": float64(0), "wind": float64(0), "neutral": float64(0), "multi": float64(1), "warp": float64(0), "bridge": float64(0), "sanctuary": float64(0), "shrine": float64(0), "prophecyShop": float64(0), "cardShop": float64(0)}, detail["tileCounts"])

	replaced := changeBoardLayout(t, token, ref(changed), 1, 1, nil, nil)

	require.Equal(t, "ChangeBoardLayoutSuccess", replaced["__typename"])
	detail = waitBoard(t, token, replaced["id"], replaced["revision"])
	require.Empty(t, detail["tiles"])
	require.Empty(t, detail["connections"])
	require.Equal(t, map[string]any{"land": float64(0), "base": float64(0), "checkpoint": float64(0), "fire": float64(0), "earth": float64(0), "water": float64(0), "wind": float64(0), "neutral": float64(0), "multi": float64(0), "warp": float64(0), "bridge": float64(0), "sanctuary": float64(0), "shrine": float64(0), "prophecyShop": float64(0), "cardShop": float64(0)}, detail["tileCounts"])
	same := changeBoardLayout(t, token, ref(replaced), 1, 1, nil, nil)
	require.Equal(t, replaced, same)
}

func TestChangeBoardLayout_ReturnsFieldErrorPerViolation(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))

	rangeErrors := changeBoardLayout(t, token, board, 0, 33, []map[string]any{boardTile(99, 99, "LAND")}, nil)
	layoutErrors := changeBoardLayout(t, token, board, 3, 2,
		[]map[string]any{boardTile(0, 0, "LAND"), boardTile(3, 2, "LAND"), boardTile(0, 0, "BASE"), boardTile(1, 1, "LAND")},
		[]map[string]any{boardConnection(0, 0, 1, 1), boardConnection(0, 0, 0, 1), boardConnection(1, 1, 1, 0), boardConnection(0, 1, 0, 0)})

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldOutOfRange", "field": "width", "min": float64(1), "max": float64(32)},
		map[string]any{"__typename": "FieldOutOfRange", "field": "height", "min": float64(1), "max": float64(32)},
	}}, rangeErrors)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldOutOfRange", "field": "tiles.1.land.x", "min": float64(0), "max": float64(2)},
		map[string]any{"__typename": "FieldOutOfRange", "field": "tiles.1.land.y", "min": float64(0), "max": float64(1)},
		map[string]any{"__typename": "FieldDuplicated", "field": "tiles.2"},
		map[string]any{"__typename": "FieldNotAdjacent", "field": "connections.0"},
		map[string]any{"__typename": "FieldNotFound", "field": "connections.1.b"},
		map[string]any{"__typename": "FieldNotFound", "field": "connections.2.b"},
		map[string]any{"__typename": "FieldNotFound", "field": "connections.3.a"},
		map[string]any{"__typename": "FieldDuplicated", "field": "connections.3"},
	}}, layoutErrors)
}

func TestChangeBoardLayout_ReturnsFieldErrorWithWrittenKindInPath(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))

	invalid := changeBoardLayout(t, token, board, 2, 1,
		[]map[string]any{boardTile(2, 0, "BASE"), boardTile(0, 1, "CHECKPOINT")}, nil)

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldOutOfRange", "field": "tiles.0.base.x", "min": float64(0), "max": float64(1)},
		map[string]any{"__typename": "FieldOutOfRange", "field": "tiles.1.checkpoint.y", "min": float64(0), "max": float64(0)},
	}}, invalid)
}

// @oneOf の「ちょうど 1 つ」は、変数で送られた値だと GraphQL の層（gqlparser・gqlgen）が確かめず、presentation 層で確かめる
func TestChangeBoardLayout_ReturnsFieldErrorForTileWithoutExactlyOneKind(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))
	position := map[string]any{"x": 0, "y": 0}

	invalid := changeBoardLayout(t, token, board, 3, 1,
		[]map[string]any{{}, {"base": position, "checkpoint": position}, boardTile(2, 0, "LAND")}, nil)

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldInvalidFormat", "field": "tiles.0"},
		map[string]any{"__typename": "FieldInvalidFormat", "field": "tiles.1"},
	}}, invalid)
}

func defaultRulesInput(targetMagic, startingMagic, lapBonus, checkpointBonus, roundLimit, diceMin, diceMax, baseLandValue, lapBonusPerTerritory int) map[string]any {
	return map[string]any{
		"targetMagic": targetMagic, "startingMagic": startingMagic, "lapBonus": lapBonus, "checkpointBonus": checkpointBonus,
		"roundLimit": roundLimit, "diceMin": diceMin, "diceMax": diceMax, "baseLandValue": baseLandValue, "lapBonusPerTerritory": lapBonusPerTerritory,
	}
}

func TestChangeBoardDefaultRules_ShowsNewValuesAndKeepsLayout(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))
	withLayout := changePublishableLayout(t, token, board)

	changed := changeBoardDefaultRules(t, token, withLayout, defaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 150, 40))

	require.Equal(t, "ChangeBoardDefaultRulesSuccess", changed["__typename"])
	detail := waitBoard(t, token, changed["id"], changed["revision"])
	require.Equal(t, map[string]any{"targetMagic": float64(5000), "startingMagic": float64(0), "lapBonus": float64(200), "checkpointBonus": float64(50), "roundLimit": float64(12), "diceMin": float64(2), "diceMax": float64(8), "baseLandValue": float64(150), "lapBonusPerTerritory": float64(40)}, detail["defaultRules"])
	require.Len(t, detail["tiles"], 3)
	same := changeBoardDefaultRules(t, token, ref(changed), defaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 150, 40))
	require.Equal(t, changed, same)
}

func TestChangeBoardDefaultRules_ReturnsFieldErrorPerViolation(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))

	tooSmall := changeBoardDefaultRules(t, token, board, defaultRulesInput(0, -1, -2, -3, 0, 0, 6, 0, -1))
	diceReversed := changeBoardDefaultRules(t, token, board, defaultRulesInput(8000, 600, 300, 100, 30, 4, 3, 100, 20))
	notGreater := changeBoardDefaultRules(t, token, board, defaultRulesInput(600, 600, 0, 0, 30, 1, 6, 100, 20))

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldTooSmall", "field": "targetMagic", "min": float64(1)},
		map[string]any{"__typename": "FieldTooSmall", "field": "startingMagic", "min": float64(0)},
		map[string]any{"__typename": "FieldTooSmall", "field": "lapBonus", "min": float64(0)},
		map[string]any{"__typename": "FieldTooSmall", "field": "checkpointBonus", "min": float64(0)},
		map[string]any{"__typename": "FieldTooSmall", "field": "roundLimit", "min": float64(1)},
		map[string]any{"__typename": "FieldTooSmall", "field": "diceMin", "min": float64(1)},
		map[string]any{"__typename": "FieldTooSmall", "field": "baseLandValue", "min": float64(1)},
		map[string]any{"__typename": "FieldTooSmall", "field": "lapBonusPerTerritory", "min": float64(0)},
	}}, tooSmall)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldNotGreaterThan", "field": "targetMagic", "than": "startingMagic"},
	}}, notGreater)
	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldNotGreaterThan", "field": "diceMax", "than": "diceMin"},
	}}, diceReversed)
}

func problemBaseCount(positions ...map[string]any) map[string]any {
	return map[string]any{"__typename": "BaseCountProblem", "message": "board must have exactly one base", "positions": positionList(positions)}
}

func problemNoCheckpoint() map[string]any {
	return map[string]any{"__typename": "NoCheckpointProblem", "message": "board must have at least one checkpoint"}
}

func problemUnreachable(positions ...map[string]any) map[string]any {
	return map[string]any{
		"__typename": "UnreachableTilesProblem", "message": "board has tiles that cannot be reached from the base", "positions": positionList(positions),
	}
}

func problemUnpaired(positions ...map[string]any) map[string]any {
	return map[string]any{
		"__typename": "UnpairedTilesProblem", "message": "board has warps or bridges without a pair", "positions": positionList(positions),
	}
}

func positionList(positions []map[string]any) []any {
	list := make([]any, 0, len(positions))
	for _, pos := range positions {
		list = append(list, pos)
	}
	return list
}

func position(x, y int) map[string]any {
	return map[string]any{"x": float64(x), "y": float64(y)}
}

// 使用可なら、詳細の publishProblems と同じ理由で断る。使用不可なら確かめずに公開でき、理由は詳細に残る
func TestPublishBoard_RefusesUnmetLayoutOnlyWhenAvailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "空-"+testhelper.UniqueID(t))

	refused := publishMaster(t, token, "BOARD", board)
	unavailable := changeBoardAvailability(t, token, board, "UNAVAILABLE")
	published := requirePublished(t, token, "BOARD", unavailable)

	require.Equal(t, map[string]any{"__typename": "MasterPublishRefused", "problems": []any{
		map[string]any{"__typename": "BaseCountProblem", "positions": []any{}},
		map[string]any{"__typename": "NoCheckpointProblem"},
	}}, refused)
	detail := waitBoard(t, token, published["id"], published["revision"])
	require.Equal(t, "PUBLISHED", detail["publication"])
	require.Equal(t, []any{problemBaseCount(), problemNoCheckpoint()}, detail["publishProblems"])
}

// 保存のたびに投影が理由を計算するので、公開を押す前に読んで分かる。理由は 拠点の数 → チェックポイント → 行けないマス の順
func TestBoard_ShowsPublishProblemsPerReasonAndEmptyWhenLayoutMeetsConditions(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))
	registered := waitBoard(t, token, board["id"], board["revision"])
	twoBases := changeBoardLayout(t, token, board, 3, 3,
		[]map[string]any{boardTile(2, 1, "BASE"), boardTile(0, 0, "BASE"), boardTile(1, 1, "LAND")}, nil)
	twoBasesDetail := waitBoard(t, token, twoBases["id"], twoBases["revision"])
	unreachable := changeBoardLayout(t, token, ref(twoBases), 3, 3,
		[]map[string]any{boardTile(0, 0, "BASE"), boardTile(1, 0, "CHECKPOINT"), boardTile(2, 2, "LAND")},
		[]map[string]any{boardConnection(0, 0, 1, 0)})
	unreachableDetail := waitBoard(t, token, unreachable["id"], unreachable["revision"])
	publishable := changePublishableLayout(t, token, ref(unreachable))
	publishableDetail := waitBoard(t, token, publishable["id"], publishable["revision"])

	require.Equal(t, []any{problemBaseCount(), problemNoCheckpoint()}, registered["publishProblems"])
	require.Equal(t, []any{problemBaseCount(position(0, 0), position(2, 1)), problemNoCheckpoint()}, twoBasesDetail["publishProblems"])
	require.Equal(t, []any{problemUnreachable(position(2, 2))}, unreachableDetail["publishProblems"])
	require.Empty(t, publishableDetail["publishProblems"])
}

// 公開は中身が同じでも何度でもでき、使用可否の同じ値への変更は revision を進めない
func TestPublishBoard_CanBeRepeatedAndShowsChangedUntilRepublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedBoard(t, token, "公開-"+testhelper.UniqueID(t))

	again := requirePublished(t, token, "BOARD", published)
	againDetail := waitBoard(t, token, published["id"], again["revision"])
	unavailable := changeBoardAvailability(t, token, again, "UNAVAILABLE")
	same := changeBoardAvailability(t, token, ref(unavailable), "UNAVAILABLE")
	unavailableDetail := waitBoard(t, token, published["id"], unavailable["revision"])
	republished := requirePublished(t, token, "BOARD", unavailable)
	republishedDetail := waitBoard(t, token, published["id"], republished["revision"])

	require.NotEqual(t, published["revision"], again["revision"])
	require.Equal(t, "PUBLISHED", againDetail["publication"])
	require.Equal(t, "ChangeBoardAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, unavailable, same)
	require.Equal(t, "UNAVAILABLE", unavailableDetail["availability"])
	require.Equal(t, "CHANGED", unavailableDetail["publication"])
	require.Equal(t, "UNAVAILABLE", republishedDetail["availability"])
	require.Equal(t, "PUBLISHED", republishedDetail["publication"])
}

// 名前は公開・使用可否によらず、すべてのボードの中で一意。削除すると使えるようになる
func TestBoardName_IsUniqueAmongAllBoardsRegardlessOfStates(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published := publishedBoard(t, token, "公開-"+id)
	unpublished := registerBoard(t, token, "未公開-"+id)

	sameAsPublished := boardOperation(t, token, registerBoardMutation, "registerBoard", map[string]any{"name": " 公開-" + id})
	renameToPublished := renameBoard(t, token, unpublished, "公開-"+id)
	unavailable := changeBoardAvailability(t, token, published, "UNAVAILABLE")
	sameAsUnavailable := boardOperation(t, token, registerBoardMutation, "registerBoard", map[string]any{"name": "公開-" + id})
	deleted := deleteBoard(t, token, unpublished)
	reused := boardOperation(t, token, registerBoardMutation, "registerBoard", map[string]any{"name": "未公開-" + id})

	require.Equal(t, "BoardNameAlreadyInUseError", sameAsPublished["__typename"])
	require.Equal(t, "BoardNameAlreadyInUseError", renameToPublished["__typename"])
	require.Equal(t, "ChangeBoardAvailabilitySuccess", unavailable["__typename"])
	require.Equal(t, "BoardNameAlreadyInUseError", sameAsUnavailable["__typename"])
	require.Equal(t, "DeleteBoardSuccess", deleted["__typename"])
	require.Equal(t, "RegisterBoardSuccess", reused["__typename"])
}

// 名前・レイアウト・既定のルールは公開した後も使用不可でも変えられ、公開したものは変更ありになる
func TestBoardEditing_IsAllowedWhenPublishedOrUnavailable(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	published := publishedBoard(t, token, "公開-"+id)
	unavailable := ref(changeBoardAvailability(t, token, registerBoard(t, token, "使用不可-"+id), "UNAVAILABLE"))
	tests := []struct {
		name  string
		board map[string]any
		want  string
	}{
		{name: "published", board: published, want: "CHANGED"},
		{name: "unavailable", board: unavailable, want: "UNPUBLISHED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renamed := renameBoard(t, token, tt.board, "別名-"+tt.name[:3]+"-"+id)
			require.Equal(t, "RenameBoardSuccess", renamed["__typename"])
			layout := changePublishableLayout(t, token, ref(renamed))
			require.Equal(t, "ChangeBoardLayoutSuccess", layout["__typename"])

			rules := changeBoardDefaultRules(t, token, ref(layout), defaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 150, 40))

			require.Equal(t, "ChangeBoardDefaultRulesSuccess", rules["__typename"])
			detail := waitBoard(t, token, tt.board["id"], rules["revision"])
			require.Equal(t, "別名-"+tt.name[:3]+"-"+id, detail["name"])
			require.Equal(t, tt.want, detail["publication"])
			require.Len(t, detail["tiles"], 3)
			require.EqualValues(t, 5000, detail["defaultRules"].(map[string]any)["targetMagic"])
		})
	}
}

// 公開したことがあるものは、使用不可にしても消せない（スターターセットから使われうるため）
func TestDeleteBoard_IsRejectedOncePublished(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	published := publishedBoard(t, token, "公開-"+testhelper.UniqueID(t))

	whenPublished := deleteBoard(t, token, published)
	unavailable := changeBoardAvailability(t, token, published, "UNAVAILABLE")
	whenUnavailable := deleteBoard(t, token, ref(unavailable))

	require.Equal(t, "BoardAlreadyPublishedError", whenPublished["__typename"])
	require.Equal(t, "BoardAlreadyPublishedError", whenUnavailable["__typename"])
}

// 比べるのは操作の revision のタグだけ。変更は、同じものを変える操作と、すべてを読む削除の revision を古くする
func TestBoardMutations_ReturnRevisionConflictWhenBoardChangedAfterRevision(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	nameChanged := registerBoard(t, token, "名前-"+id)
	require.Equal(t, "RenameBoardSuccess", renameBoard(t, token, nameChanged, "名前2-"+id)["__typename"])
	layoutChanged := registerBoard(t, token, "レイアウト-"+id)
	require.Equal(t, "ChangeBoardLayoutSuccess", changePublishableLayout(t, token, layoutChanged)["__typename"])
	rulesChanged := registerBoard(t, token, "ルール-"+id)
	require.Equal(t, "ChangeBoardDefaultRulesSuccess", changeBoardDefaultRules(t, token, rulesChanged, defaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 150, 40))["__typename"])
	availabilityChanged := registerBoard(t, token, "使用可否-"+id)
	require.Equal(t, "ChangeBoardAvailabilitySuccess", changeBoardAvailability(t, token, availabilityChanged, "UNAVAILABLE")["__typename"])
	layout := map[string]any{"width": 1, "height": 1, "tiles": []any{}, "connections": []any{}, "pairs": []any{}}
	tests := []struct {
		name     string
		stale    map[string]any
		mutation string
		field    string
		extra    map[string]any
	}{
		{name: "rename_after_name", stale: nameChanged, mutation: renameBoardMutation, field: "renameBoard", extra: map[string]any{"name": "名前3-" + id}},
		{name: "delete_after_name", stale: nameChanged, mutation: deleteBoardMutation, field: "deleteBoard"},
		{name: "change_layout_after_layout", stale: layoutChanged, mutation: changeBoardLayoutMutation, field: "changeBoardLayout", extra: layout},
		{name: "delete_after_layout", stale: layoutChanged, mutation: deleteBoardMutation, field: "deleteBoard"},
		{name: "change_default_rules_after_rules", stale: rulesChanged, mutation: changeBoardDefaultRulesMutation, field: "changeBoardDefaultRules", extra: defaultRulesInput(6000, 0, 200, 50, 12, 2, 8, 150, 40)},
		{name: "delete_after_rules", stale: rulesChanged, mutation: deleteBoardMutation, field: "deleteBoard"},
		{name: "change_availability_after_availability", stale: availabilityChanged, mutation: changeBoardAvailabilityMutation, field: "changeBoardAvailability", extra: map[string]any{"availability": "AVAILABLE"}},
		{name: "delete_after_availability", stale: availabilityChanged, mutation: deleteBoardMutation, field: "deleteBoard"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := boardOperation(t, token, tt.mutation, tt.field, boardInput(tt.stale, tt.extra))

			require.Equal(t, "RevisionConflictError", result["__typename"])
		})
	}
}

// 名前・レイアウト・既定のルール・使用可否は別の境界なので、互いの変更で revision を古くしない
func TestBoardMutations_DifferentBoundariesDoNotConflict(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	board := registerBoard(t, token, "草原-"+id)

	renamed := renameBoard(t, token, board, "砂漠-"+id)
	layout := changePublishableLayout(t, token, board)
	rules := changeBoardDefaultRules(t, token, board, defaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 150, 40))
	availability := changeBoardAvailability(t, token, board, "UNAVAILABLE")

	require.Equal(t, "RenameBoardSuccess", renamed["__typename"])
	require.Equal(t, "ChangeBoardLayoutSuccess", layout["__typename"])
	require.Equal(t, "ChangeBoardDefaultRulesSuccess", rules["__typename"])
	require.Equal(t, "ChangeBoardAvailabilitySuccess", availability["__typename"])
}

func TestDeleteBoard_RemovesUnpublishedBoardAndFreesName(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	name := "草原-" + testhelper.UniqueID(t)
	board := registerBoard(t, token, name)
	waitBoard(t, token, board["id"], board["revision"])

	deleted := deleteBoard(t, token, board)

	require.Equal(t, map[string]any{"__typename": "DeleteBoardSuccess", "id": board["id"]}, deleted)
	registerBoard(t, token, name)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		found, err := client.TryData(t.Context(), token, boardQuery, map[string]any{"id": board["id"]}, "board")
		if assert.NoError(c, err) {
			assert.Equal(c, "BoardNotFoundError", found["__typename"])
		}
	})
}

func TestBoardOperations_ReturnResultTypeWhenNotFoundOrNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))
	unknown := map[string]any{"id": uuid.NewString(), "revision": "1"}
	rules := boardInput(unknown, defaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 150, 40))
	layout := boardInput(unknown, map[string]any{"width": 1, "height": 1, "tiles": []any{}, "connections": []any{}, "pairs": []any{}})
	tests := []struct {
		name      string
		token     string
		operation string
		field     string
		variables map[string]any
		want      string
	}{
		{name: "detail_of_unknown", token: operators.Token(t), operation: boardQuery, field: "board",
			variables: map[string]any{"id": uuid.NewString()}, want: "BoardNotFoundError"},
		{name: "rename_unknown", token: operators.Token(t), operation: renameBoardMutation, field: "renameBoard",
			variables: map[string]any{"input": boardInput(unknown, map[string]any{"name": "草原-" + testhelper.UniqueID(t)})}, want: "BoardNotFoundError"},
		{name: "change_layout_unknown", token: operators.Token(t), operation: changeBoardLayoutMutation, field: "changeBoardLayout",
			variables: map[string]any{"input": layout}, want: "BoardNotFoundError"},
		{name: "change_default_rules_unknown", token: operators.Token(t), operation: changeBoardDefaultRulesMutation, field: "changeBoardDefaultRules",
			variables: map[string]any{"input": rules}, want: "BoardNotFoundError"},
		{name: "delete_unknown", token: operators.Token(t), operation: deleteBoardMutation, field: "deleteBoard",
			variables: map[string]any{"input": unknown}, want: "BoardNotFoundError"},
		{name: "change_availability_unknown", token: operators.Token(t), operation: changeBoardAvailabilityMutation, field: "changeBoardAvailability",
			variables: map[string]any{"input": boardInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "BoardNotFoundError"},
		{name: "list_by_not_operator", token: notOperator, operation: boardsListQuery, field: "boards",
			variables: map[string]any{}, want: "ForbiddenError"},
		{name: "detail_by_not_operator", token: notOperator, operation: boardQuery, field: "board",
			variables: map[string]any{"id": uuid.NewString()}, want: "ForbiddenError"},
		{name: "register_by_not_operator", token: notOperator, operation: registerBoardMutation, field: "registerBoard",
			variables: map[string]any{"input": map[string]any{"name": "草原-" + testhelper.UniqueID(t)}}, want: "ForbiddenError"},
		{name: "rename_by_not_operator", token: notOperator, operation: renameBoardMutation, field: "renameBoard",
			variables: map[string]any{"input": boardInput(unknown, map[string]any{"name": "草原"})}, want: "ForbiddenError"},
		{name: "change_layout_by_not_operator", token: notOperator, operation: changeBoardLayoutMutation, field: "changeBoardLayout",
			variables: map[string]any{"input": layout}, want: "ForbiddenError"},
		{name: "change_default_rules_by_not_operator", token: notOperator, operation: changeBoardDefaultRulesMutation, field: "changeBoardDefaultRules",
			variables: map[string]any{"input": rules}, want: "ForbiddenError"},
		{name: "delete_by_not_operator", token: notOperator, operation: deleteBoardMutation, field: "deleteBoard",
			variables: map[string]any{"input": unknown}, want: "ForbiddenError"},
		{name: "change_availability_by_not_operator", token: notOperator, operation: changeBoardAvailabilityMutation, field: "changeBoardAvailability",
			variables: map[string]any{"input": boardInput(unknown, map[string]any{"availability": "AVAILABLE"})}, want: "ForbiddenError"},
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

func checkBoardLayout(t *testing.T, token string, width, height int, tiles, connections []map[string]any) map[string]any {
	t.Helper()
	return checkBoardLayoutWithPairs(t, token, width, height, tiles, connections, nil)
}

func checkBoardLayoutWithPairs(t *testing.T, token string, width, height int, tiles, connections, pairs []map[string]any) map[string]any {
	t.Helper()
	if tiles == nil {
		tiles = []map[string]any{}
	}
	if connections == nil {
		connections = []map[string]any{}
	}
	if pairs == nil {
		pairs = []map[string]any{}
	}
	return client.Data(t, token, checkBoardLayoutQuery,
		map[string]any{"input": map[string]any{"width": width, "height": height, "tiles": tiles, "connections": connections, "pairs": pairs}}, "checkBoardLayout")
}

// 詳細の publishProblems と同じ理由・順を、保存せずに返す。何も保存しない（ボードの revision が進まない）
func TestCheckBoardLayout_ReturnsProblemsPerReasonAndSavesNothing(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))

	empty := checkBoardLayout(t, token, 3, 3, nil, nil)
	twoBases := checkBoardLayout(t, token, 3, 3, []map[string]any{boardTile(2, 1, "BASE"), boardTile(0, 0, "BASE")}, nil)
	unreachable := checkBoardLayout(t, token, 3, 3,
		[]map[string]any{boardTile(0, 0, "BASE"), boardTile(1, 0, "CHECKPOINT"), boardTile(2, 2, "LAND"), boardTile(0, 2, "LAND")},
		[]map[string]any{boardConnection(0, 0, 1, 0)})
	publishable := checkBoardLayout(t, token, 3, 3,
		[]map[string]any{boardTile(0, 0, "BASE"), boardTile(1, 0, "LAND"), boardTile(2, 0, "CHECKPOINT")},
		[]map[string]any{boardConnection(0, 0, 1, 0), boardConnection(1, 0, 2, 0)})

	require.Equal(t, map[string]any{"__typename": "CheckBoardLayoutSuccess", "publishProblems": []any{problemBaseCount(), problemNoCheckpoint()}}, empty)
	require.Equal(t, map[string]any{"__typename": "CheckBoardLayoutSuccess", "publishProblems": []any{
		problemBaseCount(position(0, 0), position(2, 1)), problemNoCheckpoint(),
	}}, twoBases)
	require.Equal(t, map[string]any{"__typename": "CheckBoardLayoutSuccess", "publishProblems": []any{problemUnreachable(position(0, 2), position(2, 2))}}, unreachable)
	require.Equal(t, map[string]any{"__typename": "CheckBoardLayoutSuccess", "publishProblems": []any{}}, publishable)
	detail := waitBoard(t, token, board["id"], board["revision"])
	require.Empty(t, detail["tiles"])
	changed := changeBoardLayout(t, token, board, 1, 1, nil, nil)
	require.Equal(t, "ChangeBoardLayoutSuccess", changed["__typename"])
}

// 入力の誤りは保存と同じ項目のパスになる
func TestCheckBoardLayout_ReturnsSameFieldErrorsAsChangeBoardLayout(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))
	position := map[string]any{"x": 0, "y": 0}
	tests := []struct {
		name        string
		width       int
		height      int
		tiles       []map[string]any
		connections []map[string]any
	}{
		{name: "size_out_of_range", width: 0, height: 33, tiles: []map[string]any{boardTile(99, 99, "LAND")}},
		{name: "layout_violations", width: 3, height: 2,
			tiles:       []map[string]any{boardTile(0, 0, "LAND"), boardTile(3, 2, "LAND"), boardTile(0, 0, "BASE"), boardTile(1, 1, "LAND")},
			connections: []map[string]any{boardConnection(0, 0, 1, 1), boardConnection(0, 0, 0, 1), boardConnection(1, 1, 1, 0), boardConnection(0, 1, 0, 0)}},
		{name: "written_kind_in_path", width: 2, height: 1, tiles: []map[string]any{boardTile(2, 0, "BASE"), boardTile(0, 1, "CHECKPOINT")}},
		{name: "tile_without_exactly_one_kind", width: 3, height: 1,
			tiles: []map[string]any{{}, {"base": position, "checkpoint": position}, boardTile(2, 0, "LAND")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			saved := changeBoardLayout(t, token, board, tt.width, tt.height, tt.tiles, tt.connections)
			checked := checkBoardLayout(t, token, tt.width, tt.height, tt.tiles, tt.connections)

			require.Equal(t, "ValidationErrors", checked["__typename"])
			require.Equal(t, saved, checked)
		})
	}
}

func TestCheckBoardLayout_ReturnsForbiddenErrorWhenNotOperator(t *testing.T) {
	t.Parallel()
	notOperator := key.Sign(t, idptest.ValidClaims("not-operator"))

	forbidden := checkBoardLayout(t, notOperator, 1, 1, nil, nil)

	require.Equal(t, "ForbiddenError", forbidden["__typename"])
}

func boardSpecialTile(x, y int, field string) map[string]any {
	return map[string]any{field: map[string]any{"x": x, "y": y}}
}

// 転送円・橋・施設 4 つを置き、離れた転送円どうし・橋どうしを対にして保存する。読むと、種類は __typename、対は a → b（a が小さい側）の順で戻り、数も数えられる
func TestChangeBoardLayout_ShowsSpecialTilesAndPairs(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))

	changed := changeBoardLayoutWithPairs(t, token, board, 4, 2,
		[]map[string]any{
			boardSpecialTile(3, 1, "warp"), boardSpecialTile(0, 0, "warp"), boardSpecialTile(1, 0, "bridge"), boardSpecialTile(2, 1, "bridge"),
			boardSpecialTile(0, 1, "sanctuary"), boardSpecialTile(1, 1, "shrine"), boardSpecialTile(2, 0, "prophecyShop"), boardSpecialTile(3, 0, "cardShop"),
		}, nil,
		[]map[string]any{boardPair(3, 1, 0, 0), boardPair(1, 0, 2, 1)})

	require.Equal(t, "ChangeBoardLayoutSuccess", changed["__typename"])
	detail := waitBoard(t, token, changed["id"], changed["revision"])
	require.Equal(t, []any{
		map[string]any{"__typename": "WarpTile", "x": float64(0), "y": float64(0)},
		map[string]any{"__typename": "BridgeTile", "x": float64(1), "y": float64(0)},
		map[string]any{"__typename": "ProphecyShopTile", "x": float64(2), "y": float64(0)},
		map[string]any{"__typename": "CardShopTile", "x": float64(3), "y": float64(0)},
		map[string]any{"__typename": "SanctuaryTile", "x": float64(0), "y": float64(1)},
		map[string]any{"__typename": "ShrineTile", "x": float64(1), "y": float64(1)},
		map[string]any{"__typename": "BridgeTile", "x": float64(2), "y": float64(1)},
		map[string]any{"__typename": "WarpTile", "x": float64(3), "y": float64(1)},
	}, detail["tiles"])
	require.Equal(t, []any{
		map[string]any{"a": position(0, 0), "b": position(3, 1)},
		map[string]any{"a": position(1, 0), "b": position(2, 1)},
	}, detail["pairs"])
	require.Equal(t, map[string]any{
		"land": float64(0), "base": float64(0), "checkpoint": float64(0), "fire": float64(0), "earth": float64(0), "water": float64(0), "wind": float64(0), "neutral": float64(0), "multi": float64(0),
		"warp": float64(2), "bridge": float64(2), "sanctuary": float64(1), "shrine": float64(1), "prophecyShop": float64(1), "cardShop": float64(1),
	}, detail["tileCounts"])

	cleared := changeBoardLayout(t, token, ref(changed), 4, 2, []map[string]any{boardSpecialTile(0, 0, "warp"), boardSpecialTile(3, 1, "warp")}, nil)

	require.Equal(t, "ChangeBoardLayoutSuccess", cleared["__typename"])
	require.Empty(t, waitBoard(t, token, cleared["id"], cleared["revision"])["pairs"])
}

func TestChangeBoardLayout_ReturnsFieldErrorPerPairViolation(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))
	tiles := []map[string]any{
		boardSpecialTile(0, 0, "warp"), boardSpecialTile(1, 0, "warp"), boardSpecialTile(2, 0, "warp"), boardSpecialTile(0, 1, "bridge"),
		boardSpecialTile(1, 1, "shrine"), boardSpecialTile(2, 1, "bridge"),
	}
	pairs := []map[string]any{
		boardPair(0, 0, 1, 0),
		boardPair(2, 0, 0, 0),
		boardPair(0, 0, 0, 1),
		boardPair(2, 0, 2, 0),
		boardPair(0, 1, 1, 1),
		boardPair(0, 1, 2, 1),
		boardPair(1, 0, 0, 0),
		boardPair(2, 1, 0, 1),
		boardPair(1, 0, 5, 5),
	}

	invalid := changeBoardLayoutWithPairs(t, token, board, 3, 2, tiles, nil, pairs)
	checked := checkBoardLayoutWithPairs(t, token, 3, 2, tiles, nil, pairs)

	require.Equal(t, map[string]any{"__typename": "ValidationErrors", "errors": []any{
		map[string]any{"__typename": "FieldDuplicated", "field": "pairs.1.b"},
		map[string]any{"__typename": "FieldPairKindMismatch", "field": "pairs.2"},
		map[string]any{"__typename": "FieldPairedWithSelf", "field": "pairs.3"},
		map[string]any{"__typename": "FieldNotPairable", "field": "pairs.4.b"},
		map[string]any{"__typename": "FieldDuplicated", "field": "pairs.6"},
		map[string]any{"__typename": "FieldDuplicated", "field": "pairs.7"},
		map[string]any{"__typename": "FieldNotFound", "field": "pairs.8.b"},
	}}, invalid)
	require.Equal(t, invalid, checked)
}

// 相手のいない転送円・橋は保存でき、読むと・判定すると同じ理由（相手のいない転送円・橋の座標）が出る。対にすると理由が消える
func TestBoard_ShowsUnpairedTilesAsPublishProblemUntilPaired(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	board := registerBoard(t, token, "草原-"+testhelper.UniqueID(t))
	tiles := []map[string]any{
		boardTile(0, 0, "BASE"), boardTile(1, 0, "CHECKPOINT"), boardSpecialTile(2, 0, "warp"), boardSpecialTile(0, 1, "bridge"), boardSpecialTile(2, 1, "warp"), boardSpecialTile(1, 1, "cardShop"),
	}
	connections := []map[string]any{boardConnection(0, 0, 1, 0), boardConnection(1, 0, 2, 0), boardConnection(0, 0, 0, 1), boardConnection(0, 1, 1, 1), boardConnection(1, 1, 2, 1)}

	unpaired := changeBoardLayoutWithPairs(t, token, board, 3, 2, tiles, connections, []map[string]any{boardPair(2, 0, 2, 1)})
	require.Equal(t, "ChangeBoardLayoutSuccess", unpaired["__typename"])
	detail := waitBoard(t, token, unpaired["id"], unpaired["revision"])
	checked := checkBoardLayoutWithPairs(t, token, 3, 2, tiles, connections, []map[string]any{boardPair(2, 0, 2, 1)})

	require.Equal(t, []any{problemUnpaired(position(0, 1))}, detail["publishProblems"])
	require.Equal(t, map[string]any{"__typename": "CheckBoardLayoutSuccess", "publishProblems": []any{problemUnpaired(position(0, 1))}}, checked)

	// カード屋を橋に替えて対にすると、理由が消える
	pairedTiles := []map[string]any{
		boardTile(0, 0, "BASE"), boardTile(1, 0, "CHECKPOINT"), boardSpecialTile(2, 0, "warp"), boardSpecialTile(0, 1, "bridge"), boardSpecialTile(2, 1, "warp"), boardSpecialTile(1, 1, "bridge"),
	}
	paired := changeBoardLayoutWithPairs(t, token, ref(unpaired), 3, 2, pairedTiles, connections, []map[string]any{boardPair(2, 0, 2, 1), boardPair(0, 1, 1, 1)})
	require.Equal(t, "ChangeBoardLayoutSuccess", paired["__typename"])
	require.Empty(t, waitBoard(t, token, paired["id"], paired["revision"])["publishProblems"])
}

// 削除したボードへの操作は、削除の前に見た revision でも、登録していない ID と分けて削除済みを返す
func TestBoardMutations_ReturnDeletedErrorAfterDeletion(t *testing.T) {
	t.Parallel()
	token := operators.Token(t)
	id := testhelper.UniqueID(t)
	board := registerBoard(t, token, "草原-"+id)
	require.Equal(t, "DeleteBoardSuccess", deleteBoard(t, token, board)["__typename"])

	renamed := renameBoard(t, token, board, "砂漠-"+id)
	published := publishMaster(t, token, "BOARD", board)

	require.Equal(t, "BoardDeletedError", renamed["__typename"])
	require.Equal(t, "MasterNotFoundError", published["__typename"])
}
