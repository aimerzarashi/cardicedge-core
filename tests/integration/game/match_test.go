package game_test

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/constraint/constrainttest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/collection"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

const matchQuery = `query ($id: UUID!) {
	match(id: $id) {
		__typename
		... on Match {
			id revision round
			rules { targetMagic startingMagic lapBonus checkpointBonus roundLimit diceMin diceMax baseLandValue lapBonusPerTerritory maxHandCards startingHandCards }
			board { width height tiles { __typename x y ... on LandTile { element } } connections { a { x y } b { x y } } pairs { a { x y } } }
			participants { kind playerId avatar { id name } position { x y } magic totalMagic hand { __typename id name cost rarity } drawPileCount discardPile { __typename id name } lastingSpellEffect { remainingTurns effect { __typename ... on MultipleDiceSpellEffect { count turns } ... on FixedDiceSpellEffect { value turns } } } turnOrder passedCheckpoints { x y } laps rewardReceived rewardCards { __typename id name cost rarity } }
			currentParticipant
			awaitingParticipant
			invadeChoices
			itemChoices
			creatureAsItemChoices
			placeUnselectables { handIndex reasons }
			invadeUnselectables { handIndex reasons }
			spellUnselectables { handIndex reasons }
			itemUnselectables { handIndex reasons }
			exchangeUnselectables { position { x y } handIndex reasons }
			invasion { position { x y } card { id name } hitPoints }
			phase actionChoices dice remainingSteps pathChoices { x y } pathStops { x y } spellChoices { handIndex targets targetPositions { x y } } placeChoices relinquishChoices { x y } lands { position { x y } level element } levelUpChoices { position { x y } level magic } exchangeChoices { position { x y } handIndex magic } elementChangeChoices { position { x y } element magic } moveChoices { from { x y } to { x y } } outcome { winners ranks reason } rewardPacks { key name }
			territories { position { x y } owner chainCount value toll relinquishMagic creature { id hitPoints card { id name cost rarity elements attack hitPoints } } }
		}
		... on MatchNotFoundError { message }
		... on PlayerNotRegisteredError { message }
	}
}`

const roomMatchQuery = `query ($id: UUID!) {
	room(id: $id) { __typename ... on Room { status match { id } } }
}`

// プレイヤー 1 人と NPC 1 人の部屋を、準備完了まで進める（ポリシーが対戦を作る）。対戦の公開 ID が部屋に付くまで待って返す。
// adjustRules は対戦ルールの入力を書き換える（nil なら見本のまま）
// 席 0 がプレイヤー、続く npcs 個の席が NPC（どの NPC の席も同じ NPC とデッキ）
func startMatch(t *testing.T, p roomPlayer, npcs int, adjustRules func(map[string]any)) string {
	t.Helper()
	matchID, _ := startMatchWithSeats(t, p, true, npcs, adjustRules)
	return matchID
}

// 席の並びを決めて対戦を始める。withPlayer が false なら全員 NPC の部屋で、作った人は参加しない。部屋の ID も返す
func startMatchWithSeats(t *testing.T, p roomPlayer, withPlayer bool, npcs int, adjustRules func(map[string]any)) (matchID, roomID string) {
	t.Helper()
	id, revision := createRoom(t, p.token)
	var seats []string
	if withPlayer {
		seats = append(seats, "PLAYER")
	}
	for range npcs {
		seats = append(seats, "NPC")
	}
	revision = roomRevision(t, roomOperation(t, p.token, "changeRoomSeats", map[string]any{"id": id, "revision": revision, "seats": seats}), "changeRoomSeats")
	rules := p.rulesInput(id, revision, p.board["id"])
	if adjustRules != nil {
		adjustRules(rules)
	}
	revision = roomRevision(t, roomOperation(t, p.token, "changeRoomMatchRules", rules), "changeRoomMatchRules")
	firstNPCSeat := 0
	if withPlayer {
		revision = roomRevision(t, roomOperation(t, p.token, "changeRoomSeatChoice", map[string]any{
			"id": id, "revision": revision, "seat": 0, "avatarId": p.avatar["id"], "deckId": p.deck["id"],
		}), "changeRoomSeatChoice")
		firstNPCSeat = 1
	}
	for seat := firstNPCSeat; seat < firstNPCSeat+npcs; seat++ {
		revision = roomRevision(t, roomOperation(t, p.token, "changeRoomSeatChoice", map[string]any{
			"id": id, "revision": revision, "seat": seat, "avatarId": p.npc["id"], "deckId": p.npc["decks"].([]any)[0].(map[string]any)["id"], "mindsetId": p.npcMindset()["id"],
		}), "changeRoomSeatChoice")
	}
	revision = roomRevision(t, roomOperation(t, p.token, "publishRoom", map[string]any{"id": id, "revision": revision}), "publishRoom")
	roomOperation(t, p.token, "declareRoomReady", map[string]any{"id": id, "revision": revision})

	testhelper.Eventually(t, func(c *assert.CollectT) {
		result, err := client.TryData(t.Context(), p.token, roomMatchQuery, map[string]any{"id": id}, "room")
		// 全員 NPC の対戦はすぐ終わって次を決める状態に進むことがあるので、対戦が結び付いていれば状態は問わない
		if !assert.NoError(c, err) || !assert.NotEqual(c, "PREPARING", result["status"]) {
			return
		}
		linked, ok := result["match"].(map[string]any)
		if !assert.True(c, ok) {
			return
		}
		matchID = linked["id"].(string)
	})
	return matchID, id
}

// プレイヤーの席の無い部屋では、NPC だけの対戦を思考パターンが最後まで進め、戦利品を選ぶ人がいないので部屋は次を決める状態に進む。
// 作った人もほかのプレイヤーも、参加していなくても対戦を読める（2026-11-17 オーナー。core#179。ほかのプレイヤーは 2026-11-27 オーナー。core#214）
func TestMatch_OwnerWatchesTheMatchOfOnlyNPCsToTheEnd(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID, roomID := startMatchWithSeats(t, p, false, 2, func(rules map[string]any) { rules["roundLimit"] = 2 })

	ended := waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["phase"] == "ENDED" })
	stranger := newPlayerToken(t)
	registerPlayer(t, stranger)
	watched := client.Data(t, stranger, matchQuery, map[string]any{"id": matchID}, "match")
	events := matchEvents(t, p.token, matchID, 0)

	participants := ended["participants"].([]any)
	require.Len(t, participants, 2)
	for _, participant := range participants {
		require.Equal(t, "NPC", participant.(map[string]any)["kind"])
	}
	require.NotNil(t, ended["outcome"])
	require.Empty(t, ended["rewardPacks"])
	require.Equal(t, "MatchEventList", events["__typename"])
	require.NotEmpty(t, events["events"])
	require.Equal(t, "Match", watched["__typename"])
	require.Equal(t, ended["revision"], watched["revision"])
	require.Empty(t, watched["rewardPacks"])
	testhelper.Eventually(t, func(c *assert.CollectT) {
		result, err := client.TryData(t.Context(), p.token, roomMatchQuery, map[string]any{"id": roomID}, "room")
		if assert.NoError(c, err) {
			assert.Equal(c, "DECIDING_NEXT", result["status"])
		}
	})
}

// 部屋の最後の準備完了で、ポリシーが部屋の条件の写しから対戦を作る。参加していない登録済みのプレイヤーも読め（core#214）、山札の並びは見せない
func TestMatch_StartsFromRoomConditionsAndIsReadableByAnyRegisteredPlayer(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, nil)
	// NPC が先の順番なら、NPC のターンが済んでプレイヤーの番になるのを待つ（NPC は対戦が始まるとすぐ動く）
	found := waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["awaitingParticipant"] == float64(0) })
	stranger := newPlayerToken(t)
	registerPlayer(t, stranger)
	watched := client.Data(t, stranger, matchQuery, map[string]any{"id": matchID}, "match")

	require.Equal(t, "Match", found["__typename"])
	require.Equal(t, matchID, found["id"])
	// 始めたときの 4 つのイベント以上（NPC が先に動いていれば、その分だけ進んでいる）
	require.GreaterOrEqual(t, found["revision"].(float64), float64(4))
	require.Equal(t, float64(1), found["round"])
	require.Equal(t, map[string]any{
		"targetMagic": float64(5000), "startingMagic": float64(300), "lapBonus": float64(200), "checkpointBonus": float64(50),
		"roundLimit": float64(20), "diceMin": float64(1), "diceMax": float64(8), "baseLandValue": float64(100), "lapBonusPerTerritory": float64(20), "maxHandCards": float64(6), "startingHandCards": float64(5),
	}, found["rules"])
	board := found["board"].(map[string]any)
	require.NotEmpty(t, board["tiles"])
	participants := found["participants"].([]any)
	require.Len(t, participants, 2)
	player := participants[0].(map[string]any)
	npc := participants[1].(map[string]any)
	require.Equal(t, "PLAYER", player["kind"])
	require.Equal(t, p.playerID, player["playerId"])
	require.Equal(t, idAndName(p.avatar), player["avatar"])
	require.Equal(t, "NPC", npc["kind"])
	require.Nil(t, npc["playerId"])
	require.Equal(t, idAndName(p.npc), npc["avatar"])
	// プレイヤーはまだ動いていない（NPC は先に動いていることがあるので見ない）
	require.Equal(t, float64(300), player["magic"])
	require.Equal(t, map[string]any{"x": float64(0), "y": float64(0)}, player["position"])
	require.Empty(t, player["passedCheckpoints"])
	require.Equal(t, float64(0), player["laps"])
	// 山札は並びも中身も見せず枚数だけ。手札は配る枚数まで引き、デッキが足りなければある分だけ（NPC のデッキは配る枚数より少ない）
	require.Len(t, player["hand"], 5)
	require.Equal(t, float64(2), player["drawPileCount"])
	require.NotEmpty(t, npc["hand"])
	require.Equal(t, float64(0), npc["drawPileCount"])
	// 捨て札は、まだ何も使っていないので空。続いているスペルの効果も無い
	require.Empty(t, player["discardPile"])
	require.Nil(t, player["lastingSpellEffect"])
	// 順番は 0 と 1 の並べ替えで、先頭の人の番から始まる
	require.ElementsMatch(t, []any{float64(0), float64(1)}, []any{player["turnOrder"], npc["turnOrder"]})
	require.Equal(t, "DRAWING", found["phase"])
	require.Nil(t, found["dice"])
	require.Equal(t, float64(0), found["remainingSteps"])
	require.Empty(t, found["pathChoices"])
	require.Empty(t, found["pathStops"])
	require.Nil(t, found["outcome"])
	// 戦利品は終わるまで受け取れない
	require.Equal(t, false, player["rewardReceived"])
	require.Empty(t, player["rewardCards"])
	require.Empty(t, found["rewardPacks"])
	require.Equal(t, "Match", watched["__typename"])
	require.Equal(t, matchID, watched["id"])
}

// 条件に合う対戦の状態になるまで待つ（NPC の番はポリシーが進める）
func waitMatch(t *testing.T, token, matchID string, condition func(map[string]any) bool) map[string]any {
	t.Helper()
	var found map[string]any
	testhelper.Eventually(t, func(c *assert.CollectT) {
		result, err := client.TryData(t.Context(), token, matchQuery, map[string]any{"id": matchID}, "match")
		if !assert.NoError(c, err) || !assert.Equal(c, "Match", result["__typename"]) {
			return
		}
		if assert.True(c, condition(result)) {
			found = result
		}
	})
	return found
}

func matchOperationQuery(name string) string {
	upper := strings.ToUpper(name[:1]) + name[1:]
	validation := ""
	if name == "discardMatchCard" || name == "chooseMatchPath" || name == "chooseMatchRewardPack" || name == "placeMatchCreature" || name == "relinquishMatchTerritory" || name == "levelUpMatchLand" || name == "exchangeMatchCreature" || name == "changeMatchLandElement" || name == "moveMatchCreature" || name == "invadeMatchTerritory" || name == "attackMatchTerritory" || name == "defendMatchTerritory" || name == "useMatchSpell" || name == "useMatchCreatureAsItem" {
		validation = "... on ValidationErrors { errors { __typename field ... on FieldOutOfRange { min max } } }"
	}
	// 戦利品のパックを選ぶ結果は、番を問わない代わりに、受け取り済みの誤りを持つ
	notYourTurn, alreadyReceived := "... on MatchNotYourTurnError { message }", ""
	if name == "chooseMatchRewardPack" {
		notYourTurn, alreadyReceived = "", "... on MatchRewardAlreadyReceivedError { message }"
	}
	return fmt.Sprintf(`mutation ($input: %sInput!) {
		%s(input: $input) {
			__typename
			... on %sSuccess { id revision }
			%s
			... on MatchNotFoundError { message }
			%s
			... on MatchPhaseNotAllowedError { message }
			%s
			... on RevisionConflictError { message }
			... on PlayerNotRegisteredError { message }
		}
	}`, upper, name, upper, validation, notYourTurn, alreadyReceived)
}

const matchPathCourseQuery = `query ($id: UUID!, $stop: BoardPositionInput!, $through: [BoardPositionInput!]!) {
	matchPathCourse(id: $id, stop: $stop, through: $through) {
		__typename
		... on MatchPathCourse { revision tiles { x y } count routes { path { x y } positions { x y } } }
		... on MatchNotFoundError { message }
		... on PlayerNotRegisteredError { message }
	}
}`

func matchPathCourse(t *testing.T, token, matchID string, stop any, through []any) map[string]any {
	t.Helper()
	return client.Data(t, token, matchPathCourseQuery, map[string]any{"id": matchID, "stop": stop, "through": through}, "matchPathCourse")
}

func matchOperation(t *testing.T, token, name string, input map[string]any) map[string]any {
	t.Helper()
	return client.Data(t, token, matchOperationQuery(name), map[string]any{"input": input}, name)
}

// 成功を確かめ、新しい revision を返す
func matchRevision(t *testing.T, result map[string]any, name string) int {
	t.Helper()
	require.Equal(t, strings.ToUpper(name[:1])+name[1:]+"Success", result["__typename"])
	return int(result["revision"].(float64))
}

// プレイヤーの番で、core が出す actionChoices から操作を 1 つする（段階を見ない。どの段階でどの操作を選べるかを画面に持たせないため）。
// 止まったマスの行動（配置・侵略）を先に選び、無ければ版で領地コマンドを回してどの操作も通し、それも無ければ払う・終える。
// 対象は core が出す選択肢の最初。次の revision を返す
func playMatchAction(t *testing.T, token, matchID string, m map[string]any) int {
	t.Helper()
	revision := int(m["revision"].(float64))
	input := map[string]any{"id": matchID, "revision": revision}
	actions := m["actionChoices"].([]any)
	require.NotEmpty(t, actions)
	has := func(action string) bool { return slices.Contains(actions, any(action)) }
	first := func(name string) map[string]any {
		choices := m[name].([]any)
		require.NotEmpty(t, choices)
		choice, _ := choices[0].(map[string]any)
		return choice
	}
	firstIndex := func(name string) any {
		choices := m[name].([]any)
		require.NotEmpty(t, choices)
		return choices[0]
	}
	operate := func(name string) int { return matchRevision(t, matchOperation(t, token, name, input), name) }
	switch {
	case has("DRAW_CARD"):
		return operate("drawMatchCard")
	case has("DISCARD_CARD"):
		input["handIndex"] = 0
		return operate("discardMatchCard")
	case has("ROLL_DICE"):
		return operate("rollMatchDice")
	case has("CHOOSE_PATH"):
		// 止まるマスを選び、通るマスを足して 1 つの道まで狭める。道の path を渡すと止まるマスまで進む（core#203・core#204）
		stop := firstIndex("pathStops")
		through := []any{}
		course := matchPathCourse(t, token, matchID, stop, through)
		for course["count"].(float64) > 1 && len(course["routes"].([]any)) == 0 {
			// 押していない通るマスを 1 つ足すと、道は減るか変わらない（減らなければ次のマスを足す。マスで狭められなければ routes が返る）
			added := false
			for _, tile := range course["tiles"].([]any) {
				if !slices.ContainsFunc(through, func(chosen any) bool { return assert.ObjectsAreEqual(chosen, tile) }) {
					through, added = append(through, tile), true
					break
				}
			}
			require.True(t, added)
			narrowed := matchPathCourse(t, token, matchID, stop, through)
			require.LessOrEqual(t, narrowed["count"], course["count"])
			course = narrowed
		}
		require.Equal(t, float64(revision), course["revision"])
		route := course["routes"].([]any)[0].(map[string]any)
		path := route["path"].([]any)
		positions := route["positions"].([]any)
		require.Contains(t, m["pathChoices"], path[0])
		require.Equal(t, path[0], positions[0])
		require.Equal(t, stop, positions[len(positions)-1])
		input["path"] = path
		return operate("chooseMatchPath")
	case has("PLACE_CREATURE"):
		input["handIndex"] = firstIndex("placeChoices")
		return operate("placeMatchCreature")
	case has("INVADE_TERRITORY"):
		input["handIndex"] = firstIndex("invadeChoices")
		return operate("invadeMatchTerritory")
	case has("ATTACK_WITHOUT_ITEM"):
		require.NotNil(t, m["invasion"])
		return operate("attackMatchTerritory")
	case has("DEFEND_WITHOUT_ITEM"):
		require.NotNil(t, m["invasion"])
		return operate("defendMatchTerritory")
	case has("RELINQUISH_TERRITORY"):
		input["position"] = firstIndex("relinquishChoices")
		return operate("relinquishMatchTerritory")
	case has("MOVE_CREATURE") && revision%4 == 2:
		choice := first("moveChoices")
		input["from"], input["to"] = choice["from"], choice["to"]
		return operate("moveMatchCreature")
	case has("CHANGE_LAND_ELEMENT") && revision%3 == 1:
		choice := first("elementChangeChoices")
		input["position"], input["element"] = choice["position"], choice["element"]
		return operate("changeMatchLandElement")
	case has("EXCHANGE_CREATURE") && revision%3 == 0:
		choice := first("exchangeChoices")
		input["position"], input["handIndex"] = choice["position"], choice["handIndex"]
		return operate("exchangeMatchCreature")
	case has("LEVEL_UP_LAND"):
		choice := first("levelUpChoices")
		input["position"], input["level"] = choice["position"], choice["level"]
		return operate("levelUpMatchLand")
	case has("PAY_TOLL"):
		return operate("payMatchToll")
	case has("END_TURN"):
		return operate("endMatchTurn")
	}
	require.FailNow(t, fmt.Sprintf("unexpected actions: %v", actions))
	return 0
}

// プレイヤーの番は GraphQL の操作で、NPC の番はポリシーに任せて、ラウンドの上限で終わるまで最後まで進める
func TestMatch_PlayerAndNPCPlayTheMatchToTheEndThroughGraphQL(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	// NPC を 2 人にし、3 人の順番の中で NPC の番が必ず続くようにする（NPC だけが続く番もポリシーで進むこと）
	matchID := startMatch(t, p, 2, func(rules map[string]any) { rules["roundLimit"] = 2 })
	const playerSeat = float64(0)

	stranger := newPlayerToken(t)
	registerPlayer(t, stranger)
	for step := 0; ; step++ {
		require.Less(t, step, 300)
		m := waitMatch(t, p.token, matchID, func(m map[string]any) bool {
			return m["phase"] == "ENDED" || m["awaitingParticipant"] == playerSeat
		})
		if m["phase"] == "ENDED" {
			break
		}
		assertOperationsAreRejected(t, p.token, stranger, matchID, m)
		next := playMatchAction(t, p.token, matchID, m)
		// 配置の段階は、配置しても配置しなくてもターンが終わる
		if m["phase"] != "ENDING" && m["phase"] != "PLACING" {
			continue
		}
		// ターンを終えた直後は NPC の番（上限のラウンドの最後のプレイヤーなら対戦が終わっている）。番でない操作は断られ、何も変わらない。
		// NPC は終えた直後から動くので、先に動いていれば revision の食い違いで断られる（どちらも断られたことに変わりはない）
		result := matchOperation(t, p.token, "drawMatchCard", map[string]any{"id": matchID, "revision": next})
		require.Contains(t, []any{"MatchNotYourTurnError", "RevisionConflictError", "MatchPhaseNotAllowedError"}, result["__typename"])
	}

	final := waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["phase"] == "ENDED" })
	outcome := final["outcome"].(map[string]any)
	require.Equal(t, "ROUND_LIMIT", outcome["reason"])
	require.Equal(t, float64(2), final["round"])
	// 勝つのは魔力が最も多い人（同じならすべて）
	var best float64 = -1
	var expected []any
	for i, participant := range final["participants"].([]any) {
		magic := participant.(map[string]any)["totalMagic"].(float64)
		switch {
		case magic > best:
			best, expected = magic, []any{float64(i)}
		case magic == best:
			expected = append(expected, float64(i))
		}
	}
	require.Equal(t, expected, outcome["winners"])
	// 順位は魔力の多い順で、同じ魔力は同じ順位（競技の順位）
	participants := final["participants"].([]any)
	ranks := make([]any, len(participants))
	for i, participant := range participants {
		rank := float64(1)
		for _, other := range participants {
			if other.(map[string]any)["magic"].(float64) > participant.(map[string]any)["magic"].(float64) {
				rank++
			}
		}
		ranks[i] = rank
	}
	require.Equal(t, ranks, outcome["ranks"])
	// 終わった対戦への操作は、段階が合わないものとして断られる
	ended := matchOperation(t, p.token, "endMatchTurn", map[string]any{"id": matchID, "revision": final["revision"]})
	require.Equal(t, "MatchPhaseNotAllowedError", ended["__typename"])
}

// プレイヤーの番に、今の段階に合わない操作・範囲の外の入力・古い revision・参加していない人の操作が断られ、何も変わらないこと。
// 参加していない人も、読むこと（コース）はできる（core#214）
func assertOperationsAreRejected(t *testing.T, token, strangerToken, matchID string, m map[string]any) {
	t.Helper()
	revision := m["revision"]
	input := map[string]any{"id": matchID, "revision": revision}
	// 段階が違う操作（引く段階の中では、振れない）
	if m["phase"] != "ROLLING" {
		require.Equal(t, "MatchPhaseNotAllowedError", matchOperation(t, token, "rollMatchDice", input)["__typename"])
	}
	stale := matchOperation(t, token, "endMatchTurn", map[string]any{"id": matchID, "revision": int(revision.(float64)) - 1})
	require.Equal(t, "RevisionConflictError", stale["__typename"])
	hidden := matchOperation(t, strangerToken, "drawMatchCard", input)
	require.Equal(t, "MatchNotFoundError", hidden["__typename"])
	watchedCourse := matchPathCourse(t, strangerToken, matchID, map[string]any{"x": 0, "y": 0}, []any{})
	require.Equal(t, "MatchPathCourse", watchedCourse["__typename"])
	// 分かれ道で選ぶ段階でなければ、道は無い
	if m["phase"] != "CHOOSING_PATH" {
		outside := matchPathCourse(t, token, matchID, map[string]any{"x": 0, "y": 0}, []any{})
		require.Equal(t, "MatchPathCourse", outside["__typename"])
		require.Equal(t, float64(0), outside["count"])
	}
	invalid := matchOperation(t, token, "discardMatchCard", map[string]any{"id": matchID, "revision": revision, "handIndex": 99})
	if m["phase"] == "DISCARDING" {
		require.Equal(t, "ValidationErrors", invalid["__typename"])
		require.Equal(t, []any{map[string]any{"__typename": "FieldOutOfRange", "field": "handIndex", "min": float64(0), "max": float64(len(m["participants"].([]any)[0].(map[string]any)["hand"].([]any)) - 1)}}, invalid["errors"])
	} else {
		require.Equal(t, "MatchPhaseNotAllowedError", invalid["__typename"])
	}
	// 見本のデッキにはスペルが無いので、振る段階でも手札の範囲の外になる
	spell := matchOperation(t, token, "useMatchSpell", map[string]any{"id": matchID, "revision": revision, "handIndex": 99})
	if m["phase"] == "ROLLING" {
		require.Equal(t, "ValidationErrors", spell["__typename"])
		require.Equal(t, []any{map[string]any{"__typename": "FieldOutOfRange", "field": "handIndex", "min": float64(0), "max": float64(len(m["participants"].([]any)[0].(map[string]any)["hand"].([]any)) - 1)}}, spell["errors"])
		require.Empty(t, m["spellChoices"])
		// 選べない手札はすべて、スペルでないという理由つきで返る（core#213）
		hand := m["participants"].([]any)[0].(map[string]any)["hand"].([]any)
		unselectables := m["spellUnselectables"].([]any)
		require.Len(t, unselectables, len(hand))
		for i, unselectable := range unselectables {
			require.Equal(t, map[string]any{"handIndex": float64(i), "reasons": []any{"NOT_SPELL"}}, unselectable)
		}
	} else {
		require.Equal(t, "MatchPhaseNotAllowedError", spell["__typename"])
	}
	// (9,9) は盤面に無く、選べる行き先の中に無い
	unselectable := matchOperation(t, token, "chooseMatchPath", map[string]any{"id": matchID, "revision": revision, "path": []any{map[string]any{"x": 9, "y": 9}}})
	if m["phase"] == "CHOOSING_PATH" {
		require.Equal(t, "ValidationErrors", unselectable["__typename"])
		require.Equal(t, []any{map[string]any{"__typename": "FieldNotFound", "field": "path"}}, unselectable["errors"])
	} else {
		require.Equal(t, "MatchPhaseNotAllowedError", unselectable["__typename"])
	}
}

const matchProgressSubscription = `subscription ($id: UUID!) {
	matchProgress(id: $id) {
		__typename
		... on MatchProgress { id revision occurredAt }
		... on MatchNotFoundError { message }
		... on PlayerNotRegisteredError { message }
	}
}`

const matchEventsQuery = `query ($id: UUID!, $after: Int!) {
	matchEvents(id: $id, after: $after) {
		__typename
		... on MatchEventList {
			events {
				__typename revision occurredAt
				changes { phase totalMagics { participant totalMagic } territoryValues { position { x y } value toll level chainCount } }
				... on MatchTurnOrderDecidedEvent { order }
				... on MatchHandsDealtEvent { cards hands { participant cards { id name } } }
				... on MatchCardDrawnEvent { participant card { __typename id name cost rarity } }
				... on MatchCardDiscardedEvent { participant handIndex card { __typename id name cost rarity } }
				... on MatchDiscardPileShuffledEvent { participant drawPileCount }
				... on MatchHandLimitExceededEvent { participant handCount maxHandCards }
				... on MatchSpellUsedEvent { participant handIndex card { id name } cost spellChoices { handIndex } }
				... on MatchMagicGainedEvent { participant magic laps magicPerLap }
				... on MatchSpellEffectStartedEvent { participant target effect { remainingTurns effect { __typename ... on MultipleDiceSpellEffect { count turns } ... on FixedDiceSpellEffect { value turns } } } }
				... on MatchSpellEffectEndedEvent { participant }
				... on MatchSpellCreatureDamagedEvent { participant position { x y } creature damage remainingHitPoints }
				... on MatchLapCreatureHitPointsRecoveredEvent { participant position { x y } creature card { __typename id name cost rarity } amount hitPoints }
				... on MatchInvadingCreatureDestroyedEvent { participant card { id name } position { x y } }
				... on MatchDefendingCreatureDestroyedEvent { participant card { id name } position { x y } }
				... on MatchBoardCreatureDestroyedEvent { participant card { id name } position { x y } }
				... on MatchCreaturePlacedEvent { participant handIndex card { __typename id name cost rarity } creature position { x y } cost placeChoices }
				... on MatchTollCreatureEffectActivatedEvent { position { x y } percent toll multipliedToll }
				... on MatchDestructionCreatureEffectActivatedEvent { participant owner card { id name } activatedEffect { kind } }
				... on MatchCardReturnedToHandEvent { participant owner card { id name } }
				... on MatchMagicReceivedEvent { participant owner magic }
				... on MatchTollPaidEvent { participant owner position { x y } magic }
				... on MatchTerritoryInvadedEvent { participant handIndex card { id name } position { x y } cost defendingCreatureCard { id name } invadeChoices }
				... on MatchItemChosenEvent { participant handIndex card { id name } itemChoices creatureAsItemChoices }
				... on MatchCreatureAsItemChosenEvent { participant handIndex card { id name } itemChoices creatureAsItemChoices }
				... on MatchItemChoiceConcealedEvent { participant }
				... on MatchItemUsedEvent { participant handIndex card { id name } cost }
				... on MatchCreatureUsedAsItemEvent { participant handIndex card { id name } cost }
				... on MatchItemSkippedEvent { participant itemChoices creatureAsItemChoices }
				... on MatchLandLeveledUpEvent { participant position { x y } level magic }
				... on MatchLandElementChangedEvent { participant position { x y } element magic baseLandValue multiplier }
				... on MatchCreatureMovedEvent { participant from { x y } to { x y } creature }
				... on MatchTerritoryInvadedByMoveEvent { participant from { x y } position { x y } creature card { id name } defendingCreatureCard { id name } }
				... on MatchCreatureExchangedEvent { participant position { x y } handIndex card { id name } creature cost returnedCard { id name } exchangeChoices { position { x y } handIndex } }
				... on MatchBattleStartedEvent { attacker { attack hitPoints } defender { attack hitPoints } }
				... on MatchBattleSupportEffectActivatedEvent { side positions { x y } bonusPerTerritory change { attackDelta hitPointsDelta attack hitPoints } }
				... on MatchBattleTerrainEffectActivatedEvent { side element level bonusPerLevel change { attackDelta hitPointsDelta attack hitPoints } }
				... on MatchBattleCreatureEffectActivatedEvent {
					side card { id name } change { attackDelta hitPointsDelta attack hitPoints }
					activatedEffect { ...activatedEffectFields }
				}
				... on MatchBattleItemEffectActivatedEvent {
					side card { id name } change { attackDelta hitPointsDelta attack hitPoints } opponentChange { attackDelta hitPointsDelta attack hitPoints }
					activatedEffect { ...activatedEffectFields }
				}
				... on MatchCreatureStruckEvent { striker damage remainingHitPoints }
				... on MatchInvasionSucceededEvent { participant position { x y } creature territoryHitPoints }
				... on MatchInvasionFailedEvent { participant position { x y } card { id name } returnedToHand territoryHitPoints returnedTo { x y } returnedHitPoints }
				... on MatchTerritoryRelinquishedEvent { participant position { x y } creature magic }
				... on MatchMagicDepletedEvent { participant magic }
				... on MatchDiceRolledEvent { participant value dice spellEffect { __typename ... on MultipleDiceSpellEffect { count turns } ... on FixedDiceSpellEffect { value turns } } }
				... on MatchPieceMovedEvent { participant to { x y } }
				... on MatchCheckpointPassedEvent { participant checkpoint { x y } magic }
				... on MatchLapCompletedEvent { participant magic lapBonus territoryBonus territoryCount lapBonusPerTerritory }
				... on MatchTurnEndedEvent { participant }
				... on MatchEndedEvent { winners ranks reason }
				... on MatchRewardDrawnEvent { participant pack rewardCards { __typename id name cost rarity } }
			}
		}
		... on MatchNotFoundError { message }
		... on PlayerNotRegisteredError { message }
	}
}

fragment activatedEffectFields on Effect {
	__typename kind
	... on AttackModifierEffect { value } ... on HitPointsModifierEffect { value }
	... on AttackOverrideEffect { minimum maximum } ... on HitPointsOverrideEffect { minimum maximum }
	... on AttackMultiplierEffect { percent }
}`

func matchEvents(t *testing.T, token, matchID string, after int) map[string]any {
	t.Helper()
	return client.Data(t, token, matchEventsQuery, map[string]any{"id": matchID, "after": after}, "matchEvents")
}

// 自分の番まで進める（NPC が先なら、その番が済むのを待つ）
func waitMyTurn(t *testing.T, token, matchID string) map[string]any {
	t.Helper()
	return waitMatch(t, token, matchID, func(m map[string]any) bool { return m["awaitingParticipant"] == float64(0) })
}

// つないだ直後に今の版が届き、プレイヤーの操作で版が進めばすぐ届き、変わらなくても間隔ごとに届く
func TestMatchProgress_SendsTheCurrentRevisionThenEachAdvanceAndRepeatsWhenUnchanged(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, nil)
	before := waitMyTurn(t, p.token, matchID)
	stream := client.Subscribe(t, p.token, matchProgressSubscription, map[string]any{"id": matchID})

	first := stream.Next(t, "matchProgress")
	repeated := stream.Next(t, "matchProgress")
	next := matchRevision(t, matchOperation(t, p.token, "drawMatchCard", map[string]any{"id": matchID, "revision": before["revision"]}), "drawMatchCard")
	// 操作の前に送り直された分は、まだ古い版
	var advanced map[string]any
	for {
		advanced = stream.Next(t, "matchProgress")
		if advanced["revision"] == float64(next) {
			break
		}
		require.Equal(t, before["revision"], advanced["revision"])
	}

	require.Equal(t, "MatchProgress", first["__typename"])
	require.Equal(t, matchID, first["id"])
	require.Equal(t, before["revision"], first["revision"])
	require.NotEmpty(t, first["occurredAt"])
	require.Equal(t, first, repeated)
	require.Equal(t, matchID, advanced["id"])
	require.NotEqual(t, first["occurredAt"], advanced["occurredAt"])
}

// 無い対戦は、MatchNotFoundError を 1 回送って閉じる
func TestMatchProgress_SendsMatchNotFoundOnceAndClosesForUnknownMatches(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	stream := client.Subscribe(t, p.token, matchProgressSubscription, map[string]any{"id": "00000000-0000-4000-8000-000000000000"})

	result := stream.Next(t, "matchProgress")

	require.Equal(t, "MatchNotFoundError", result["__typename"])
	stream.RequireCompleted(t)
}

// 参加していない登録済みのプレイヤーにも、今の版を送る（対戦のデバッグの画面を参加者以外も開けるように。core#214）
func TestMatchProgress_SendsTheCurrentRevisionToPlayersWhoAreNotParticipants(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, nil)
	before := waitMyTurn(t, p.token, matchID)
	stranger := newPlayerToken(t)
	registerPlayer(t, stranger)
	stream := client.Subscribe(t, stranger, matchProgressSubscription, map[string]any{"id": matchID})

	result := stream.Next(t, "matchProgress")

	require.Equal(t, "MatchProgress", result["__typename"])
	require.Equal(t, matchID, result["id"])
	require.Equal(t, before["revision"], result["revision"])
}

func TestMatchProgress_RejectsConnectionsWithoutAValidToken(t *testing.T) {
	t.Parallel()

	status, stream, err := client.SubscribeTry(t.Context(), "", matchProgressSubscription, map[string]any{"id": "00000000-0000-4000-8000-000000000000"})

	require.NoError(t, err)
	require.Equal(t, 401, status)
	require.Nil(t, stream)
}

// 対戦が終わっただけでは閉じず、全員（プレイヤー）が戦利品を受け取った版を送ってから閉じる。つないだままの購読も、受け取った後につないだ購読も同じ
func TestMatchProgress_ClosesAfterSendingTheRevisionWhereEveryPlayerReceivedTheReward(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, func(rules map[string]any) { rules["roundLimit"] = 1 })
	live := client.Subscribe(t, p.token, matchProgressSubscription, map[string]any{"id": matchID})
	live.Next(t, "matchProgress")

	ended := playUntilEnded(t, p, matchID)
	var last map[string]any
	for last == nil || last["revision"] != ended["revision"] {
		next := live.Next(t, "matchProgress")
		if last != nil {
			require.GreaterOrEqual(t, next["revision"], last["revision"])
		}
		last = next
	}
	// 終わっても、受け取るまでは閉じない
	require.Equal(t, "MatchPhaseNotAllowedError", matchOperation(t, p.token, "endMatchTurn", map[string]any{"id": matchID, "revision": ended["revision"]})["__typename"])
	rewarded := matchRevision(t, matchOperation(t, p.token, "chooseMatchRewardPack", map[string]any{"id": matchID, "revision": ended["revision"], "pack": "default"}), "chooseMatchRewardPack")
	for {
		next := live.Next(t, "matchProgress")
		if int(next["revision"].(float64)) == rewarded {
			break
		}
		require.Less(t, int(next["revision"].(float64)), rewarded)
	}
	live.RequireCompleted(t)
	late := client.Subscribe(t, p.token, matchProgressSubscription, map[string]any{"id": matchID})
	lateFirst := late.Next(t, "matchProgress")
	late.RequireCompleted(t)
	require.Equal(t, float64(rewarded), lateFirst["revision"])
}

// 終わるまで進める（プレイヤーの番は GraphQL の操作、NPC の番はポリシー）。終わった対戦の状態を返す
func playUntilEnded(t *testing.T, p roomPlayer, matchID string) map[string]any {
	t.Helper()
	for step := 0; ; step++ {
		require.Less(t, step, 300)
		m := waitMatch(t, p.token, matchID, func(m map[string]any) bool {
			return m["phase"] == "ENDED" || m["awaitingParticipant"] == float64(0)
		})
		if m["phase"] == "ENDED" {
			return m
		}
		playMatchAction(t, p.token, matchID, m)
	}
}

// 終わった後にパックを選ぶと、順位の枚数のカードが重ならずに対戦に残り、ポリシーが所持品に出どころつきで足す。1 回だけ選べる
func TestMatch_PlayerChoosesRewardPackAfterTheMatchAndReceivesTheCardsInTheCollection(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, func(rules map[string]any) { rules["roundLimit"] = 1 })
	ended := playUntilEnded(t, p, matchID)
	revision := int(ended["revision"].(float64))
	rank := int(ended["outcome"].(map[string]any)["ranks"].([]any)[0].(float64))
	wantCards := min([]int{3, 2, 1, 1}[min(rank, 4)-1], 3)
	require.Equal(t, []any{map[string]any{"key": "default", "name": "通常パック"}}, ended["rewardPacks"])

	unknown := matchOperation(t, p.token, "chooseMatchRewardPack", map[string]any{"id": matchID, "revision": revision, "pack": "unknown"})
	chosen := matchOperation(t, p.token, "chooseMatchRewardPack", map[string]any{"id": matchID, "revision": revision, "pack": "default"})
	next := matchRevision(t, chosen, "chooseMatchRewardPack")
	again := matchOperation(t, p.token, "chooseMatchRewardPack", map[string]any{"id": matchID, "revision": next, "pack": "default"})
	final := waitMatch(t, p.token, matchID, func(m map[string]any) bool { return int(m["revision"].(float64)) == next })

	require.Equal(t, "ValidationErrors", unknown["__typename"])
	require.Equal(t, "FieldNotFound", unknown["errors"].([]any)[0].(map[string]any)["__typename"])
	require.Equal(t, "pack", unknown["errors"].([]any)[0].(map[string]any)["field"])
	require.Equal(t, "MatchRewardAlreadyReceivedError", again["__typename"])
	// 受け取り済みの後は、選べるパックが出ない。段階は終わったまま
	require.Equal(t, "ENDED", final["phase"])
	require.Empty(t, final["rewardPacks"])
	player := final["participants"].([]any)[0].(map[string]any)
	npc := final["participants"].([]any)[1].(map[string]any)
	require.Equal(t, true, player["rewardReceived"])
	require.Equal(t, false, npc["rewardReceived"])
	require.Empty(t, npc["rewardCards"])
	cards := player["rewardCards"].([]any)
	require.Len(t, cards, wantCards)
	ids := map[any]bool{}
	for _, c := range cards {
		ids[c.(map[string]any)["id"]] = true
	}
	require.Len(t, ids, wantCards)

	events := matchEvents(t, p.token, matchID, revision)["events"].([]any)
	require.Len(t, events, 2)
	drawn := events[0].(map[string]any)
	require.Equal(t, "MatchRewardDrawnEvent", drawn["__typename"])
	require.Equal(t, float64(0), drawn["participant"])
	require.Equal(t, "default", drawn["pack"])
	require.Len(t, drawn["rewardCards"], wantCards)
	require.Equal(t, "MatchAllRewardsReceivedEvent", events[1].(map[string]any)["__typename"])

	requireCollectionReceived(t, p, matchID, wantCards)
}

// 所持品に、この対戦の戦利品が出どころつきで 1 回だけ足されている（ポリシーの処理を待つ）
func requireCollectionReceived(t *testing.T, p roomPlayer, matchID string, wantCards int) {
	t.Helper()
	ctx := rdb.WithDB(t.Context(), gameDB)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	playerID := resolvePlayer(t, gameDB, p.playerID)
	collectionID, err := collection.NewID(constrainttest.Owner(t, ctx, collection.PlayerKey(playerID)))
	require.NoError(t, err)
	matchInternalID, err := identifier.New(registry, match.NewID).Resolve(ctx, uuid.MustParse(matchID))
	require.NoError(t, err)
	testhelper.Eventually(t, func(c *assert.CollectT) {
		var raw []byte
		err := gameDB.QueryRowContext(ctx, `SELECT payload FROM domain_events WHERE entity_id = $1 AND aggregate_version = 2`, collectionID.Int64()).Scan(&raw)
		if !assert.NoError(c, err) {
			return
		}
		var acquired collection.CardsAcquiredEvent
		assert.NoError(c, json.Unmarshal(raw, &acquired))
		assert.Equal(c, collection.NewMatchRewardSource(matchInternalID), acquired.Source)
		assert.Len(c, acquired.Cards, wantCards)
	})
	var count int
	require.NoError(t, gameDB.QueryRowContext(ctx, `SELECT count(*) FROM domain_events WHERE entity_id = $1`, collectionID.Int64()).Scan(&count))
	require.Equal(t, 2, count)
}

// 手元の版より後のイベントだけが古い順に読め、誰が（参加者の番号）と引いたカードが付く。参加していない人も読める（core#214）
func TestMatchEvents_ReturnsEventsAfterTheRevisionInOrderWithWhoDidIt(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, nil)
	before := waitMyTurn(t, p.token, matchID)
	revision := int(before["revision"].(float64))
	stranger := newPlayerToken(t)
	registerPlayer(t, stranger)

	all := matchEvents(t, p.token, matchID, 0)
	next := matchRevision(t, matchOperation(t, p.token, "drawMatchCard", map[string]any{"id": matchID, "revision": revision}), "drawMatchCard")
	after := matchEvents(t, p.token, matchID, revision)
	watched := matchEvents(t, stranger, matchID, 0)
	nothing := matchEvents(t, p.token, matchID, next)

	events := all["events"].([]any)
	require.GreaterOrEqual(t, len(events), 4)
	// 始まりの 4 つ（版は 1 から抜けなく続く）
	for i, name := range []string{"MatchCreatedEvent", "MatchTurnOrderDecidedEvent", "MatchDrawPilesShuffledEvent", "MatchHandsDealtEvent"} {
		event := events[i].(map[string]any)
		require.Equal(t, name, event["__typename"])
		require.Equal(t, float64(i+1), event["revision"])
		require.NotEmpty(t, event["occurredAt"])
	}
	require.ElementsMatch(t, []any{float64(0), float64(1)}, events[1].(map[string]any)["order"])
	require.Equal(t, float64(5), events[3].(map[string]any)["cards"])
	// 配った手札は参加者ごとに見え、誰の手札も同じに出る（始まりから再生できるように。core#202）。山札が配る枚数より少ない参加者
	// （テストの NPC のデッキ）は、ある分だけになる
	hands := events[3].(map[string]any)["hands"].([]any)
	require.Len(t, hands, 2)
	for i, raw := range hands {
		hand := raw.(map[string]any)
		require.Equal(t, float64(i), hand["participant"])
		require.NotEmpty(t, hand["cards"])
		require.LessOrEqual(t, len(hand["cards"].([]any)), 5)
	}
	for i, event := range events {
		require.Equal(t, float64(i+1), event.(map[string]any)["revision"])
	}

	require.Equal(t, "MatchEventList", after["__typename"])
	drawn := after["events"].([]any)
	require.Len(t, drawn, 1)
	event := drawn[0].(map[string]any)
	require.Equal(t, "MatchCardDrawnEvent", event["__typename"])
	require.Equal(t, float64(next), event["revision"])
	require.Equal(t, float64(0), event["participant"])
	card := event["card"].(map[string]any)
	require.NotEmpty(t, card["id"])
	require.NotEmpty(t, card["name"])
	require.Equal(t, "CreatureCardInfo", card["__typename"])
	// 対戦の中のカードは、始めたときの写しの性能
	require.Equal(t, float64(10), card["cost"])
	require.Equal(t, "NORMAL", card["rarity"])
	require.Equal(t, "MatchEventList", watched["__typename"])
	// 版は 1 から抜けなく続くので、引いた後の版までの数
	require.Len(t, watched["events"], next)
	require.Empty(t, nothing["events"])
}

// 山札の並びは見せない（イベントの型が項目を持たないので、読もうとすると問い合わせが検証で断られる）
func TestMatchEvents_DrawPilesShuffledEventHasNoFieldsToShow(t *testing.T) {
	t.Parallel()
	token := newPlayerToken(t)
	registerPlayer(t, token)

	status, body := client.Post(t, token, `query ($id: UUID!) {
		matchEvents(id: $id, after: 0) { ... on MatchEventList { events { ... on MatchDrawPilesShuffledEvent { drawPiles } } } }
	}`, map[string]any{"id": "00000000-0000-4000-8000-000000000000"})

	require.Equal(t, 422, status)
	require.Contains(t, body["errors"].([]any)[0].(map[string]any)["message"], "drawPiles")
}

// ターンのイベントは操作した参加者を持ち、NPC の番の分は NPC の番号になる
func TestMatchEvents_TurnEventsCarryTheParticipantWhoActed(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, func(rules map[string]any) { rules["roundLimit"] = 1 })
	for step := 0; ; step++ {
		require.Less(t, step, 300)
		m := waitMatch(t, p.token, matchID, func(m map[string]any) bool {
			return m["phase"] == "ENDED" || m["awaitingParticipant"] == float64(0)
		})
		if m["phase"] == "ENDED" {
			break
		}
		playMatchAction(t, p.token, matchID, m)
	}

	events := matchEvents(t, p.token, matchID, 0)["events"].([]any)

	actors := map[any]int{}
	var last map[string]any
	for _, raw := range events {
		event := raw.(map[string]any)
		if participant, ok := event["participant"]; ok {
			actors[participant]++
		}
		last = event
	}
	// プレイヤー（0）も NPC（1）もターンを行っている
	require.Positive(t, actors[float64(0)])
	require.Positive(t, actors[float64(1)])
	require.Equal(t, "MatchEndedEvent", last["__typename"])
	require.Equal(t, "ROUND_LIMIT", last["reason"])
	require.Len(t, last["ranks"], 2)
}

// 空いている土地に止まると配置の段階になり、配置したクリーチャーが領地になる（プレイヤーは GraphQL の操作で、NPC はポリシーで配置する）。
// 止まる場所はサイコロしだいなので、最後まで進めてから、配置のイベントと盤面の領地が一致することを確かめる
// 画面がイベントの再生で最後に出す値が、match の今の状態とずれない
func TestMatchEvents_ChangesUpToTheCurrentRevisionAddUpToTheMatch(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	// 領地ができるように、土地が 2 つある公開中B を選ぶ
	boards, err := meBoards(t, p.token)
	require.NoError(t, err)
	for _, raw := range boards {
		if found := raw.(map[string]any); found["name"] == "公開中B" {
			p.board = map[string]any{"id": found["id"], "name": found["name"]}
		}
	}
	require.Equal(t, "公開中B", p.board["name"])
	matchID := startMatch(t, p, 1, func(rules map[string]any) { rules["roundLimit"] = 5 })
	for step := 0; ; step++ {
		require.Less(t, step, 200)
		m := waitMatch(t, p.token, matchID, func(m map[string]any) bool {
			return m["phase"] == "ENDED" || m["awaitingParticipant"] == float64(0)
		})
		if m["phase"] == "ENDED" {
			break
		}
		playMatchAction(t, p.token, matchID, m)
	}

	final := waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["phase"] == "ENDED" })
	var phase any
	totals := map[any]any{}
	values := map[string]map[string]any{}
	key := func(position any) string {
		at := position.(map[string]any)
		return fmt.Sprint(at["x"], ",", at["y"])
	}
	// 領地が無くなった位置は changes に出ないので、イベントの事実から消す（移動で侵略した元の領地は、奪っても倒れても空く）
	var movedFrom any
	for _, raw := range matchEvents(t, p.token, matchID, 0)["events"].([]any) {
		event := raw.(map[string]any)
		if event["revision"].(float64) > final["revision"].(float64) {
			break
		}
		switch event["__typename"] {
		case "MatchTerritoryRelinquishedEvent":
			delete(values, key(event["position"]))
		case "MatchInvadingCreatureDestroyedEvent":
			// 侵略したクリーチャーは戦場の領地にいないので、移動で侵略していたら元の領地が空く
			if movedFrom != nil {
				delete(values, key(movedFrom))
			}
		case "MatchDefendingCreatureDestroyedEvent", "MatchBoardCreatureDestroyedEvent":
			delete(values, key(event["position"]))
		case "MatchCreatureMovedEvent":
			delete(values, key(event["from"]))
		case "MatchTerritoryInvadedByMoveEvent":
			movedFrom = event["from"]
		case "MatchInvasionSucceededEvent":
			if movedFrom != nil {
				delete(values, key(movedFrom))
			}
			movedFrom = nil
		case "MatchInvasionFailedEvent":
			movedFrom = nil
		}
		changes := event["changes"].(map[string]any)
		phase = changes["phase"]
		for _, changed := range changes["totalMagics"].([]any) {
			totals[changed.(map[string]any)["participant"]] = changed.(map[string]any)["totalMagic"]
		}
		for _, changed := range changes["territoryValues"].([]any) {
			territory := changed.(map[string]any)
			values[key(territory["position"])] = territory
		}
	}

	require.Equal(t, final["phase"], phase)
	for i, raw := range final["participants"].([]any) {
		require.Equal(t, raw.(map[string]any)["totalMagic"], totals[float64(i)])
	}
	levels := map[string]any{}
	for _, raw := range final["lands"].([]any) {
		land := raw.(map[string]any)
		levels[key(land["position"])] = land["level"]
	}
	require.NotEmpty(t, final["territories"])
	require.Len(t, values, len(final["territories"].([]any)))
	for _, raw := range final["territories"].([]any) {
		territory := raw.(map[string]any)
		found := values[key(territory["position"])]
		require.Equal(t, territory["value"], found["value"])
		require.Equal(t, territory["toll"], found["toll"])
		require.Equal(t, levels[key(territory["position"])], found["level"])
		// 開いた時点の連鎖の数は、出来事ごとの変化を順に当てた値と同じ（game#135）
		require.Equal(t, territory["chainCount"], found["chainCount"])
		require.GreaterOrEqual(t, found["chainCount"], float64(1))
	}
}

func TestMatch_PlacedCreaturesBecomeTheTerritoriesTheEventsSay(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	// 見本の部屋のボード（公開中A）には土地が無いので、土地が 2 つある公開中B を選ぶ
	boards, err := meBoards(t, p.token)
	require.NoError(t, err)
	for _, raw := range boards {
		if found := raw.(map[string]any); found["name"] == "公開中B" {
			p.board = map[string]any{"id": found["id"], "name": found["name"]}
		}
	}
	require.Equal(t, "公開中B", p.board["name"])
	matchID := startMatch(t, p, 1, func(rules map[string]any) { rules["roundLimit"] = 10 })
	initialBoard := waitMatch(t, p.token, matchID, func(map[string]any) bool { return true })["board"]
	for step := 0; ; step++ {
		require.Less(t, step, 300)
		m := waitMatch(t, p.token, matchID, func(m map[string]any) bool {
			return m["phase"] == "ENDED" || m["awaitingParticipant"] == float64(0)
		})
		if m["phase"] == "ENDED" {
			break
		}
		if m["phase"] == "PLACING" {
			// 手札の範囲の外は入力の誤りで、何も変わらない
			hand := m["participants"].([]any)[0].(map[string]any)["hand"].([]any)
			invalid := matchOperation(t, p.token, "placeMatchCreature", map[string]any{"id": matchID, "revision": m["revision"], "handIndex": 99})
			require.Equal(t, "ValidationErrors", invalid["__typename"])
			require.Equal(t, []any{map[string]any{"__typename": "FieldOutOfRange", "field": "handIndex", "min": float64(0), "max": float64(len(hand) - 1)}}, invalid["errors"])
		} else {
			// 配置の段階でなければ、配置できない
			wrong := matchOperation(t, p.token, "placeMatchCreature", map[string]any{"id": matchID, "revision": m["revision"], "handIndex": 0})
			require.Equal(t, "MatchPhaseNotAllowedError", wrong["__typename"])
		}
		if m["phase"] != "RELINQUISHING" {
			// 手放す段階でなければ、手放せない
			wrong := matchOperation(t, p.token, "relinquishMatchTerritory", map[string]any{"id": matchID, "revision": m["revision"], "position": map[string]any{"x": 0, "y": 0}})
			require.Equal(t, "MatchPhaseNotAllowedError", wrong["__typename"])
		}
		playMatchAction(t, p.token, matchID, m)
	}

	final := waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["phase"] == "ENDED" })
	territories := map[string]map[string]any{}
	for _, raw := range final["territories"].([]any) {
		territory := raw.(map[string]any)
		position := territory["position"].(map[string]any)
		territories[fmt.Sprint(position["x"], ",", position["y"])] = territory
	}
	totals := map[any]float64{}
	for _, territory := range territories {
		value := territory["value"].(float64)
		require.GreaterOrEqual(t, value, float64(100))
		require.Equal(t, float64(int(value)*60/100), territory["toll"])
		require.Equal(t, float64(int(value)*80/100), territory["relinquishMagic"])
		totals[territory["owner"]] += value
	}
	for i, raw := range final["participants"].([]any) {
		participant := raw.(map[string]any)
		require.Equal(t, participant["magic"].(float64)+totals[float64(i)], participant["totalMagic"])
	}
	// イベントを順に当てて、領地ごとの持ち主・クリーチャー・カードを作る（奪われた領地は最後に奪った人のもの）
	type expectedTerritory struct{ owner, creature, card any }
	expected := map[string]expectedTerritory{}
	key := func(position any) string {
		at := position.(map[string]any)
		return fmt.Sprint(at["x"], ",", at["y"])
	}
	var invadingCard any
	var lastCreature float64
	var movingFrom any
	changedElements := map[string]any{}
	changedLevels := map[string]any{}
	for _, raw := range matchEvents(t, p.token, matchID, 0)["events"].([]any) {
		event := raw.(map[string]any)
		switch event["__typename"] {
		case "MatchCreaturePlacedEvent":
			expected[key(event["position"])] = expectedTerritory{event["participant"], event["creature"], event["card"].(map[string]any)["id"]}
			// 盤面から外れたクリーチャーの ID も使い回さない
			require.Equal(t, lastCreature+1, event["creature"])
			lastCreature = event["creature"].(float64)
		case "MatchCreatureExchangedEvent":
			expected[key(event["position"])] = expectedTerritory{event["participant"], event["creature"], event["card"].(map[string]any)["id"]}
			require.Equal(t, lastCreature+1, event["creature"])
			lastCreature = event["creature"].(float64)
		case "MatchCreatureMovedEvent":
			expected[key(event["to"])] = expected[key(event["from"])]
			delete(expected, key(event["from"]))
		case "MatchTerritoryInvadedEvent":
			invadingCard, movingFrom = event["card"].(map[string]any)["id"], nil
			require.Equal(t, expected[key(event["position"])].card, event["defendingCreatureCard"].(map[string]any)["id"])
		case "MatchTerritoryInvadedByMoveEvent":
			movingFrom = event["from"]
			require.Equal(t, expected[key(event["position"])].card, event["defendingCreatureCard"].(map[string]any)["id"])
			require.Equal(t, expected[key(event["from"])].creature, event["creature"])
			require.Equal(t, expected[key(event["from"])].card, event["card"].(map[string]any)["id"])
		case "MatchInvasionSucceededEvent":
			if movingFrom != nil {
				// 動いたクリーチャーは同じ ID のまま移り、元の土地は空き地になる
				expected[key(event["position"])] = expected[key(movingFrom)]
				delete(expected, key(movingFrom))
				movingFrom = nil
				break
			}
			expected[key(event["position"])] = expectedTerritory{event["participant"], event["creature"], invadingCard}
			require.Equal(t, lastCreature+1, event["creature"])
			lastCreature = event["creature"].(float64)
		case "MatchInvasionFailedEvent":
			movingFrom = nil
		case "MatchInvadingCreatureDestroyedEvent":
			// 侵略したクリーチャーは戦場の領地にいないので、移動で侵略していたら元の領地が空く（core#181）
			if movingFrom != nil {
				require.Equal(t, expected[key(movingFrom)].card, event["card"].(map[string]any)["id"])
				delete(expected, key(movingFrom))
				break
			}
			require.Equal(t, invadingCard, event["card"].(map[string]any)["id"])
		case "MatchDefendingCreatureDestroyedEvent", "MatchBoardCreatureDestroyedEvent":
			require.Equal(t, expected[key(event["position"])].card, event["card"].(map[string]any)["id"])
			delete(expected, key(event["position"]))
		case "MatchTerritoryRelinquishedEvent":
			delete(expected, key(event["position"]))
			// 手放した土地はレベル 1 に戻る（core#193）
			delete(changedLevels, key(event["position"]))
		case "MatchLandLeveledUpEvent":
			changedLevels[key(event["position"])] = event["level"]
		case "MatchBattleSupportEffectActivatedEvent", "MatchBattleTerrainEffectActivatedEvent", "MatchBattleCreatureEffectActivatedEvent", "MatchBattleItemEffectActivatedEvent":
			requireStatDeltaMatchesBasis(t, event)
		case "MatchLandElementChangedEvent":
			require.Equal(t, event["baseLandValue"].(float64)*event["multiplier"].(float64), event["magic"])
			changedElements[key(event["position"])] = event["element"]
		case "MatchMagicGainedEvent":
			require.Equal(t, (event["laps"].(float64)+1)*event["magicPerLap"].(float64), event["magic"])
		case "MatchHandLimitExceededEvent":
			require.Greater(t, event["handCount"], event["maxHandCards"])
		case "MatchLapCreatureHitPointsRecoveredEvent":
			// 周回回復で回復するのは周回を終えた人の領地のクリーチャーで、位置とカードは直前の領地から引く（core#114）
			territory := expected[key(event["position"])]
			require.Equal(t, event["participant"], territory.owner)
			require.Equal(t, event["creature"], territory.creature)
			require.Equal(t, territory.card, event["card"].(map[string]any)["id"])
			require.Positive(t, event["amount"])
			require.GreaterOrEqual(t, event["hitPoints"], event["amount"])
		case "MatchLapCompletedEvent":
			// 内訳は、周回を終えたときの自分の領地の数から作る（core#170）
			owned := 0
			for _, territory := range expected {
				if territory.owner == event["participant"] {
					owned++
				}
			}
			require.Equal(t, float64(owned), event["territoryCount"])
			require.Equal(t, event["territoryCount"].(float64)*event["lapBonusPerTerritory"].(float64), event["territoryBonus"])
			require.Equal(t, event["lapBonus"].(float64)+event["territoryBonus"].(float64), event["magic"])
		}
	}
	// 土地が 2 つあるボードで 10 ラウンド進めるので、誰かが配置している
	require.Positive(t, lastCreature)
	// 盤面は対戦の中で属性を変えても始めた時点のまま返り、今のレベルと属性は、盤面のすべての土地について、レベルを上げた・属性を変えた
	// 出来事を順に当てた結果が lands に出る（始まりから再生する画面が、始めた時点の盤面から描くため。core#206）
	require.Equal(t, initialBoard, final["board"])
	want := []any{}
	for _, raw := range initialBoard.(map[string]any)["tiles"].([]any) {
		tile := raw.(map[string]any)
		if tile["__typename"] != "LandTile" {
			continue
		}
		position := map[string]any{"x": tile["x"], "y": tile["y"]}
		level, element := any(float64(1)), tile["element"]
		if changed, ok := changedLevels[key(position)]; ok {
			level = changed
		}
		if changed, ok := changedElements[key(position)]; ok {
			element = changed
		}
		want = append(want, map[string]any{"position": position, "level": level, "element": element})
	}
	require.Equal(t, want, final["lands"])
	require.Len(t, territories, len(expected))
	for position, want := range expected {
		territory, ok := territories[position]
		require.True(t, ok)
		creature := territory["creature"].(map[string]any)
		card := creature["card"].(map[string]any)
		require.Equal(t, want.owner, territory["owner"])
		require.Equal(t, want.creature, creature["id"])
		require.Equal(t, want.card, card["id"])
		// 戦闘の傷は残るので、カードの体力以下
		require.LessOrEqual(t, creature["hitPoints"], card["hitPoints"])
	}
}

// 侵略の操作は、侵略を選ぶ段階・守る段階の外では断られる
func TestMatch_InvasionOperationsAreRejectedOutsideTheirPhases(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID := startMatch(t, p, 1, nil)
	m := waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["phase"] == "DRAWING" && m["awaitingParticipant"] == float64(0) })
	input := map[string]any{"id": matchID, "revision": m["revision"]}

	invade := matchOperation(t, p.token, "invadeMatchTerritory", map[string]any{"id": matchID, "revision": m["revision"], "handIndex": 0})
	attack := matchOperation(t, p.token, "attackMatchTerritory", input)
	toll := matchOperation(t, p.token, "payMatchToll", input)
	defend := matchOperation(t, p.token, "defendMatchTerritory", input)
	creatureAsItem := matchOperation(t, p.token, "useMatchCreatureAsItem", map[string]any{"id": matchID, "revision": m["revision"], "handIndex": 0})

	require.Equal(t, "MatchPhaseNotAllowedError", invade["__typename"])
	require.Equal(t, "MatchPhaseNotAllowedError", creatureAsItem["__typename"])
	require.Equal(t, "MatchPhaseNotAllowedError", attack["__typename"])
	require.Equal(t, "MatchPhaseNotAllowedError", toll["__typename"])
	require.Equal(t, "MatchPhaseNotAllowedError", defend["__typename"])
	require.Empty(t, m["invadeChoices"])
	require.Empty(t, m["itemChoices"])
	require.Empty(t, m["creatureAsItemChoices"])
	require.Nil(t, m["invasion"])
}

// 増減が出どころの根拠から説明できる（下限の 0 で止まったときは、根拠の値より小さくなる）
// 発動のイベントの増減が、添えた根拠の値から決まる量と合う（AT・HP を変えない能力は増減を持たない）
func requireStatDeltaMatchesBasis(t *testing.T, event map[string]any) {
	t.Helper()
	change, ok := event["change"].(map[string]any)
	if !ok {
		return
	}
	attackDelta, hitPointsDelta := change["attackDelta"].(float64), change["hitPointsDelta"].(float64)
	switch event["__typename"] {
	case "MatchBattleSupportEffectActivatedEvent":
		require.Equal(t, float64(len(event["positions"].([]any)))*event["bonusPerTerritory"].(float64), attackDelta)
	case "MatchBattleTerrainEffectActivatedEvent":
		require.Equal(t, event["level"].(float64)*event["bonusPerLevel"].(float64), hitPointsDelta)
	case "MatchBattleCreatureEffectActivatedEvent", "MatchBattleItemEffectActivatedEvent":
		// クリーチャーとアイテムで同じ効果の型を共有する（core#178）
		effect := event["activatedEffect"].(map[string]any)
		switch effect["__typename"] {
		case "AttackModifierEffect":
			requireDeltaWithinModifier(t, map[string]any{"attackModifier": effect["value"], "hitPointsModifier": float64(0)}, attackDelta, hitPointsDelta)
		case "HitPointsModifierEffect":
			requireDeltaWithinModifier(t, map[string]any{"attackModifier": float64(0), "hitPointsModifier": effect["value"]}, attackDelta, hitPointsDelta)
		case "AttackOverrideEffect":
			require.GreaterOrEqual(t, change["attack"], effect["minimum"])
			require.LessOrEqual(t, change["attack"], effect["maximum"])
		case "HitPointsOverrideEffect":
			require.GreaterOrEqual(t, change["hitPoints"], effect["minimum"])
			require.LessOrEqual(t, change["hitPoints"], effect["maximum"])
		case "AttackMultiplierEffect":
			before := change["attack"].(float64) - attackDelta
			require.Equal(t, math.Floor(before*effect["percent"].(float64)/100), change["attack"])
		}
	}
}

func requireDeltaWithinModifier(t *testing.T, basis map[string]any, attackDelta, hitPointsDelta float64) {
	t.Helper()
	require.LessOrEqual(t, math.Abs(attackDelta), math.Abs(basis["attackModifier"].(float64)))
	require.LessOrEqual(t, math.Abs(hitPointsDelta), math.Abs(basis["hitPointsModifier"].(float64)))
	if basis["attackModifier"].(float64) >= 0 {
		require.Equal(t, basis["attackModifier"], attackDelta)
	}
	if basis["hitPointsModifier"].(float64) >= 0 {
		require.Equal(t, basis["hitPointsModifier"], hitPointsDelta)
	}
}

// 始めた後に studio で重みを変えても同じ対戦を再生できるよう、NPC の席が選んだ思考パターンの ID と重みの値が、
// 始まった対戦の NPC の参加者に写る（対戦の作成のイベントを、保存された payload で確かめる）
func TestMatch_CopiesTheMindsetOfTheChosenNPCSeatToTheNPCParticipant(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	matchID, _ := startMatchWithSeats(t, p, true, 1, nil)

	var raw []byte
	err := gameDB.QueryRowContext(t.Context(),
		`SELECT e.payload FROM domain_events e JOIN domain_entities d ON d.id = e.entity_id WHERE d.public_id = $1 AND e.aggregate_version = 1`, matchID).Scan(&raw)

	require.NoError(t, err)
	var created struct {
		Participants []struct {
			NPC *struct {
				Mindset struct {
					ID               int64          `json:"id"`
					ActionWeights    map[string]int `json:"action_weights"`
					CriterionWeights map[string]int `json:"criterion_weights"`
				} `json:"mindset"`
			} `json:"npc"`
		} `json:"participants"`
	}
	require.NoError(t, json.Unmarshal(raw, &created))
	require.Len(t, created.Participants, 2)
	require.Nil(t, created.Participants[0].NPC)
	copied := created.Participants[1].NPC.Mindset
	require.Equal(t, master.NPCAvatars.InternalMindsetPublished1.Int64(), copied.ID)
	require.Len(t, copied.ActionWeights, 19)
	for _, weight := range copied.ActionWeights {
		require.Equal(t, 2, weight)
	}
	require.Equal(t, map[string]int{"own_total_magic": 3, "rival_total_magic": 1, "territory_count": 1}, copied.CriterionWeights)
}

// 手札から選んだ出来事には、その時点で選べた手札が添えられ、選んだ手札はその中にある。NPC の出来事も同じ（再生の画面が、
// 誰の番でもプレイヤーの番と同じく選べる手札を出すため。2026-11-22 オーナー。core#200）
func TestMatch_HandPickEventsCarryTheChoicesAtThatTime(t *testing.T) {
	t.Parallel()
	p := newRoomPlayer(t)
	// 見本の部屋のボード（公開中A）には土地が無く配置・侵略が起きないので、土地のある公開中B を選ぶ
	boards, err := meBoards(t, p.token)
	require.NoError(t, err)
	for _, raw := range boards {
		if found := raw.(map[string]any); found["name"] == "公開中B" {
			p.board = map[string]any{"id": found["id"], "name": found["name"]}
		}
	}
	require.Equal(t, "公開中B", p.board["name"])
	matchID, _ := startMatchWithSeats(t, p, false, 2, func(rules map[string]any) { rules["roundLimit"] = 10 })
	waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["phase"] == "ENDED" })

	picked := 0
	// 戦闘の選びの中身は選んだ本人にだけ返り、ほかの参加者の選びは「手札を決めた」だけになる（core#185）
	shown, concealed := map[any]bool{}, map[any]bool{}
	for _, raw := range matchEvents(t, p.token, matchID, 0)["events"].([]any) {
		event := raw.(map[string]any)
		switch event["__typename"] {
		case "MatchItemChosenEvent", "MatchCreatureAsItemChosenEvent", "MatchItemSkippedEvent":
			shown[event["participant"]] = true
		case "MatchItemChoiceConcealedEvent":
			concealed[event["participant"]] = true
		}
		switch event["__typename"] {
		case "MatchCreaturePlacedEvent":
			require.Contains(t, event["placeChoices"], event["handIndex"])
			picked++
		case "MatchTerritoryInvadedEvent":
			require.Contains(t, event["invadeChoices"], event["handIndex"])
			picked++
		case "MatchItemChosenEvent":
			require.Contains(t, event["itemChoices"], event["handIndex"])
			require.NotNil(t, event["creatureAsItemChoices"])
		case "MatchCreatureAsItemChosenEvent":
			require.Contains(t, event["creatureAsItemChoices"], event["handIndex"])
		case "MatchItemSkippedEvent":
			require.NotNil(t, event["itemChoices"])
			require.NotNil(t, event["creatureAsItemChoices"])
		case "MatchSpellUsedEvent":
			require.Contains(t, handIndexesOf(event["spellChoices"]), event["handIndex"])
		case "MatchCreatureExchangedEvent":
			require.Contains(t, handIndexesOf(event["exchangeChoices"]), event["handIndex"])
		}
	}
	// 土地のあるボードで 10 ラウンドなら、NPC は少なくとも 1 回は配置か侵略をする
	require.Positive(t, picked)
	for participant := range concealed {
		require.False(t, shown[participant])
	}
}

func handIndexesOf(choices any) []any {
	var indexes []any
	for _, choice := range choices.([]any) {
		indexes = append(indexes, choice.(map[string]any)["handIndex"])
	}
	return indexes
}
