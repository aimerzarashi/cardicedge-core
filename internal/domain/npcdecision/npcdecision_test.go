package npcdecision_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/avatar/avatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/creature"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/creature/creaturetest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/deck/decktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect/effecttest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match/matchtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdecision"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/player/playertest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/spell/spelltest"
)

var startedAt = time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

// 拠点 (0,0) を含む 3×3 の外周 8 マスの輪。チェックポイントは (2,2)、ほかは属性の違う土地
func ringBoard(t *testing.T) match.Board {
	t.Helper()
	ring := []struct {
		x, y    int
		kind    string
		element string
	}{
		{0, 0, "base", ""}, {1, 0, "land", "fire"}, {2, 0, "land", "fire"}, {2, 1, "land", "water"},
		{2, 2, "checkpoint", ""}, {1, 2, "land", "earth"}, {0, 2, "land", "wind"}, {0, 1, "land", "neutral"},
	}
	var tiles []board.Tile
	var connections []board.Connection
	for i, tile := range ring {
		tiles = append(tiles, boardtest.Tile(t, tile.x, tile.y, tile.kind, tile.element))
		next := ring[(i+1)%len(ring)]
		connections = append(connections, boardtest.Connection(t, tile.x, tile.y, next.x, next.y))
	}
	return match.Board{ID: boardtest.ID(t, 5), Size: boardtest.Size(t, 3, 3), Tiles: tiles, Connections: connections}
}

func creatureCard(t *testing.T, id int64, cost, attack, hitPoints int, effects ...effect.Effect) match.DeckCard {
	t.Helper()
	spec := &match.CreatureSpec{
		Elements: creature.DefaultElements(), Attack: creaturetest.Attack(t, attack), HitPoints: creaturetest.HitPoints(t, hitPoints),
		ItemRestrictions: creature.DefaultItemRestrictions(), PlacementRestrictions: creature.DefaultPlacementRestrictions(),
		Effects: effecttest.Effects(t, effects...),
	}
	cardSpec := match.CardSpec{Cost: cardtest.Cost(t, cost), Rarity: card.RarityNormal, Creature: spec}
	return match.DeckCard{Card: cardtest.CreatureRef(t, id), Quantity: cardtest.DeckQuantity(t, 4), Spec: cardSpec}
}

func itemCard(t *testing.T, id int64) match.DeckCard {
	t.Helper()
	spec := &match.ItemSpec{Category: card.ItemCategoryWeapon, Effects: effecttest.Effects(t, effecttest.AttackModifier(20))}
	cardSpec := match.CardSpec{Cost: cardtest.Cost(t, 20), Rarity: card.RarityNormal, Item: spec}
	return match.DeckCard{Card: cardtest.Ref(t, card.ItemEntityType, id), Quantity: cardtest.DeckQuantity(t, 4), Spec: cardSpec}
}

func spellCard(t *testing.T, id int64, spellEffect effect.SpellEffect) match.DeckCard {
	t.Helper()
	cardSpec := match.CardSpec{Cost: cardtest.Cost(t, 30), Rarity: card.RarityNormal, Spell: &match.SpellSpec{Effect: spellEffect}}
	return match.DeckCard{Card: cardtest.Ref(t, card.SpellEntityType, id), Quantity: cardtest.DeckQuantity(t, 3), Spec: cardSpec}
}

// クリーチャー（援護を持つものを含む）・アイテム・スペル（対象を選ばない・プレイヤーを選ぶ・クリーチャーを選ぶ）の入ったデッキ
func npcParticipant(t *testing.T, avatar int64) match.Participant {
	t.Helper()
	return npcParticipantWith(t, avatar, npcmindset.DefaultActionWeights(), npcmindset.DefaultCriterionWeights())
}

// 思考パターンの写しの重みを指定した NPC の参加者。重みは Choose がここから読む
func npcParticipantWith(t *testing.T, avatar int64, weights npcmindset.ActionWeights, criterionWeights npcmindset.CriterionWeights) match.Participant {
	t.Helper()
	mindset := match.NPCMindset{ID: npcmindsettest.ID(t, avatar+200), ActionWeights: weights, CriterionWeights: criterionWeights}
	return match.NewNPCParticipant(npcavatartest.ID(t, avatar), npcdecktest.ID(t, avatar+100), mindset, []match.DeckCard{
		creatureCard(t, 201, 20, 30, 40),
		creatureCard(t, 202, 40, 50, 30),
		creatureCard(t, 203, 30, 20, 50, effecttest.UseCreatureAsItem(t)),
		itemCard(t, 301),
		spellCard(t, 401, spelltest.DrawCards(t, 1)),
		spellCard(t, 402, spelltest.FixedDice(t, 2, 1)),
		spellCard(t, 403, spelltest.Damage(t, 20)),
	})
}

// 全員 NPC の対戦を、完全ランダム型の選んだコマンドだけで終わりまで進める。選んだコマンドの型を数えて返す
func playToEnd(t *testing.T, seed uint64, weights npcmindset.ActionWeights, criterionWeights npcmindset.CriterionWeights) (match.Match, map[string]int) {
	t.Helper()
	random := rand.New(rand.NewPCG(seed, seed))
	cmd := &match.StartCommand{
		ID: matchtest.ID(t, 40), Participants: []match.Participant{npcParticipantWith(t, 1, weights, criterionWeights), npcParticipantWith(t, 2, weights, criterionWeights), npcParticipantWith(t, 3, weights, criterionWeights)},
		Board: ringBoard(t), Rules: matchtest.RulesOf(t, 3000, 600, 300, 100, 10, 1, 6, 5),
	}
	var state match.State = match.InitialState()
	var decided match.Command = cmd
	chosen := map[string]int{}
	for range 5000 {
		events, err := match.Decide(state, decided, startedAt, random)
		require.NoError(t, err)
		for _, event := range events {
			state, err = match.Evolve(state, event)
			require.NoError(t, err)
		}
		current := state.(match.Match)
		if current.Phase == match.PhaseEnded {
			return current, chosen
		}
		by, ok := current.AwaitingParticipant()
		require.True(t, ok)
		decided, err = npcdecision.Choose(current, by, random)
		require.NoError(t, err)
		chosen[fmt.Sprintf("%T", decided)]++
	}
	require.FailNow(t, "the match did not end")
	return match.Match{}, nil
}

func TestChoose_PlaysMatchesOfOnlyNPCsToTheEndWithCommandsDecideAccepts(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3, 4, 5} {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			ended, _ := playToEnd(t, seed, npcmindset.DefaultActionWeights(), npcmindset.DefaultCriterionWeights())

			require.NotNil(t, ended.Result)
			// 戦利品を選ぶプレイヤーがいないので、終わった時点で全員が受け取ったことになる
			require.True(t, ended.RewardsCompleted)
		})
	}
}

// 割合は見ず、どの種類も NPC の選択肢として届くことだけを確かめる（2026-11-17 オーナー。core#179）。
// 採点基準の重みをすべて 0 にするのは、既定の重みでは交換のように 4 つの基準で点の付かない種類が選ばれず（core#190）、
// 採点の振る舞いは仕様のテストで見るため。重みがすべて 0 なら候補はどれも同じ点になり、均等に選ぶ（完全ランダム）
func TestChoose_ChoosesEveryKindOfCommandAcrossMatchesWhenCriteriaAreWeightedZero(t *testing.T) {
	chosen := map[string]int{}
	for _, seed := range []uint64{1, 2, 3, 4, 5} {
		_, counts := playToEnd(t, seed, npcmindset.DefaultActionWeights(), npcmindset.CriterionWeights{})
		for kind, count := range counts {
			chosen[kind] += count
		}
	}

	tests := []struct {
		name string
		kind string
	}{
		{name: "draw", kind: "*match.DrawCommand"}, {name: "roll", kind: "*match.RollCommand"},
		{name: "use_spell", kind: "*match.UseSpellCommand"}, {name: "place", kind: "*match.PlaceCreatureCommand"},
		{name: "invade", kind: "*match.InvadeCommand"}, {name: "pay_toll", kind: "*match.PayTollCommand"},
		{name: "attack", kind: "*match.AttackCommand"}, {name: "defend", kind: "*match.DefendCommand"},
		{name: "use_creature_as_item", kind: "*match.UseCreatureAsItemCommand"}, {name: "level_up", kind: "*match.LevelUpLandCommand"},
		{name: "exchange", kind: "*match.ExchangeCreatureCommand"}, {name: "change_element", kind: "*match.ChangeLandElementCommand"},
		{name: "move", kind: "*match.MoveCreatureCommand"}, {name: "end_turn", kind: "*match.EndTurnCommand"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Positive(t, chosen[tt.kind])
		})
	}
}

// 重みが 0 の種類は、ほかに選べる種類があれば選ばない。点の付かない段階（採点基準の重みがすべて 0 の振る段階はスペルを使う・振る）で効く
// （配置・侵略の段階は採点するので、種類の重みは効かない。TestChoose_ScoredPhasesIgnoreWeightsOfActionKinds）
func TestChoose_NeverChoosesActionsWeightedZeroWhenOthersCanBeChosen(t *testing.T) {
	rolling := rollingWithSpell(t)
	by, _ := rolling.AwaitingParticipant()
	weights := npcmindset.DefaultActionWeights()
	weights[matchaction.ActionUseSpell] = 0
	rolling = withMindset(rolling, by, weights, npcmindset.CriterionWeights{})

	for seed := range uint64(20) {
		cmd, err := npcdecision.Choose(rolling, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, "*match.RollCommand", kindOf(cmd))
	}
}

// 選べる種類の重みがすべて 0 でも、均等に選んで止まらない
func TestChoose_ChoosesEvenlyWhenEveryWeightIsZero(t *testing.T) {
	ended, _ := playToEnd(t, 1, npcmindset.ActionWeights{}, npcmindset.DefaultCriterionWeights())

	require.NotNil(t, ended.Result)
}

// 重みの合計から引いた値を、並びの順に重みを積んで当てる。振る段階（採点基準の重みがすべて 0）の並びはスペルを使う → 振る
func TestChoose_ChoosesTheActionWhoseWeightRangeContainsTheDrawnValue(t *testing.T) {
	rolling := rollingWithSpell(t)
	require.Equal(t, []matchaction.Action{matchaction.ActionUseSpell, matchaction.ActionRollDice}, rolling.ActionChoices())
	by, _ := rolling.AwaitingParticipant()
	rolling = withMindset(rolling, by, npcmindset.ActionWeights{matchaction.ActionUseSpell: 1, matchaction.ActionRollDice: 3}, npcmindset.CriterionWeights{})
	tests := []struct {
		name  string
		drawn int
		want  string
	}{
		{name: "first_range", drawn: 0, want: "*match.UseSpellCommand"},
		{name: "second_range_start", drawn: 1, want: "*match.RollCommand"},
		{name: "second_range_end", drawn: 3, want: "*match.RollCommand"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 1 つ目は種類、続く値はスペルの対象を選ぶのに使う
			cmd, err := npcdecision.Choose(rolling, by, matchtest.NewSequenceRandom(tt.drawn, 0, 0))

			require.NoError(t, err)
			require.Equal(t, tt.want, fmt.Sprintf("%T", cmd))
		})
	}
}

// 全員 NPC の対戦を始め、振る段階で使えるスペルが手札にある状態まで進める
func rollingWithSpell(t *testing.T) match.Match {
	t.Helper()
	// スペルを使わずに進めるため、引く・振る・終わる・払うだけの重み
	progressWeights := npcmindset.ActionWeights{matchaction.ActionDrawCard: 1, matchaction.ActionRollDice: 1, matchaction.ActionEndTurn: 1, matchaction.ActionPayToll: 1}
	random := rand.New(rand.NewPCG(1, 1))
	cmd := &match.StartCommand{
		ID: matchtest.ID(t, 40), Participants: []match.Participant{npcParticipantWith(t, 1, progressWeights, npcmindset.DefaultCriterionWeights()), npcParticipantWith(t, 2, progressWeights, npcmindset.DefaultCriterionWeights())},
		Board: ringBoard(t), Rules: matchtest.RulesOf(t, 3000, 600, 300, 100, 10, 1, 6, 5),
	}
	var state match.State = match.InitialState()
	var decided match.Command = cmd
	for range 200 {
		events, err := match.Decide(state, decided, startedAt, random)
		require.NoError(t, err)
		for _, event := range events {
			state, err = match.Evolve(state, event)
			require.NoError(t, err)
		}
		current := state.(match.Match)
		if current.Phase == match.PhaseRolling && len(current.SpellChoices()) > 0 {
			return current
		}
		by, _ := current.AwaitingParticipant()
		decided, err = npcdecision.Choose(current, by, random)
		require.NoError(t, err)
	}
	require.FailNow(t, "no rolling phase with a spell")
	return match.Match{}
}

// 全員 NPC の 2 人の対戦を、条件に合う状態まで進める（種を変えながら探す）
func advanceUntil(t *testing.T, found func(current match.Match, by match.ParticipantIndex) bool) match.Match {
	t.Helper()
	return advanceUntilOn(t, ringBoard(t), found)
}

func advanceUntilOn(t *testing.T, matchBoard match.Board, found func(current match.Match, by match.ParticipantIndex) bool) match.Match {
	t.Helper()
	for seed := uint64(1); seed <= 300; seed++ {
		random := rand.New(rand.NewPCG(seed, seed))
		cmd := &match.StartCommand{
			ID: matchtest.ID(t, 40), Participants: []match.Participant{npcParticipant(t, 1), npcParticipant(t, 2)},
			Board: matchBoard, Rules: matchtest.RulesOf(t, 3000, 600, 300, 100, 10, 1, 6, 5),
		}
		var state match.State = match.InitialState()
		var decided match.Command = cmd
		for range 400 {
			events, err := match.Decide(state, decided, startedAt, random)
			require.NoError(t, err)
			for _, event := range events {
				state, err = match.Evolve(state, event)
				require.NoError(t, err)
			}
			current := state.(match.Match)
			if current.Phase == match.PhaseEnded {
				break
			}
			by, _ := current.AwaitingParticipant()
			if found(current, by) {
				return current
			}
			decided, err = npcdecision.Choose(current, by, random)
			require.NoError(t, err)
		}
	}
	require.FailNow(t, "no state found")
	return match.Match{}
}

func kindOf(cmd match.Command) string {
	return fmt.Sprintf("%T", cmd)
}

// 侵略する側が止まっている他人の領地の、クリーチャーの性能を差し替える（侵略の結果を確実にするため）
func withDefender(t *testing.T, current match.Match, attack, hitPoints int) match.Match {
	t.Helper()
	territory, ok := current.TerritoryAt(current.Participants[current.TurnOrder[current.Turn]].Position)
	require.True(t, ok)
	current.PlacedCreatures = append([]match.PlacedCreature(nil), current.PlacedCreatures...)
	for i := range current.PlacedCreatures {
		if current.PlacedCreatures[i].ID == territory.Creature {
			current.PlacedCreatures[i].Attack = creaturetest.Attack(t, attack)
			current.PlacedCreatures[i].HitPoints = creaturetest.HitPoints(t, hitPoints)
		}
	}
	return current
}

// 位置のクリーチャーの性能を差し替える
func withCreatureAt(t *testing.T, current match.Match, position board.Position, attack, hitPoints int) match.Match {
	t.Helper()
	territory, ok := current.TerritoryAt(position)
	require.True(t, ok)
	current.PlacedCreatures = append([]match.PlacedCreature(nil), current.PlacedCreatures...)
	for i := range current.PlacedCreatures {
		if current.PlacedCreatures[i].ID == territory.Creature {
			current.PlacedCreatures[i].Attack = creaturetest.Attack(t, attack)
			current.PlacedCreatures[i].HitPoints = creaturetest.HitPoints(t, hitPoints)
		}
	}
	return current
}

func ownedByOther(current match.Match, by match.ParticipantIndex, position board.Position) bool {
	territory, ok := current.TerritoryAt(position)
	if !ok {
		return false
	}
	owner, ok := current.TerritoryOwner(territory)
	return ok && owner != by
}

func invadingWithPlainCreatures(current match.Match, _ match.ParticipantIndex) bool {
	return current.Phase == match.PhaseInvading && len(current.InvadeChoices()) > 0
}

func TestChoose_PlacesACreatureOnAVacantLandItCanAfford(t *testing.T) {
	current := advanceUntil(t, func(current match.Match, _ match.ParticipantIndex) bool {
		return current.Phase == match.PhasePlacing && len(current.PlaceChoices()) > 0 && len(current.ActionChoices()) == 2
	})
	by, _ := current.AwaitingParticipant()

	cmd, err := npcdecision.Choose(current, by, matchtest.NewSequenceRandom(0, 0, 0))

	require.NoError(t, err)
	require.Equal(t, "*match.PlaceCreatureCommand", kindOf(cmd))
}

func TestChoose_PaysTheTollInsteadOfInvadingWithACreatureThatCertainlyLoses(t *testing.T) {
	current := advanceUntil(t, invadingWithPlainCreatures)
	current = withDefender(t, current, 500, 500)
	by, _ := current.AwaitingParticipant()

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, "*match.PayTollCommand", kindOf(cmd))
	}
}

func TestChoose_InvadesWhenTheInvasionCertainlyWins(t *testing.T) {
	current := advanceUntil(t, invadingWithPlainCreatures)
	current = withDefender(t, current, 0, 1)
	by, _ := current.AwaitingParticipant()

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, "*match.InvadeCommand", kindOf(cmd))
	}
}

// 負けて元の領地に戻るだけの移動の侵略は、費用が無くても、戦った傷（クリーチャーの消耗）の分だけ何もしないより悪い
// （消耗を数えないと何もしないと同じ点になり、くじで選ばれていた。core#191）
func TestChoose_DoesNotMoveToInvadeWhenTheCreatureOnlyComesBackHurt(t *testing.T) {
	current := advanceUntil(t, func(current match.Match, by match.ParticipantIndex) bool {
		if current.Phase != match.PhaseTerritoryCommanding {
			return false
		}
		for _, choice := range current.MoveChoices() {
			if ownedByOther(current, by, choice.To) {
				return true
			}
		}
		return false
	})
	by, _ := current.AwaitingParticipant()
	for _, choice := range current.MoveChoices() {
		if ownedByOther(current, by, choice.To) {
			// 倒せず、侵略したクリーチャーも倒れず、少しだけ傷を負う守り手
			current = withCreatureAt(t, current, choice.To, 1, 500)
		}
	}
	// 費用のかかる領地コマンド（レベルアップ・交換・属性の変更）を選べないようにし、費用の無い移動と終わりだけを比べる
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Magic = 0

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		if move, ok := cmd.(*match.MoveCreatureCommand); ok {
			require.False(t, ownedByOther(current, by, move.To))
		}
	}
}

// 相手の手札で一番強い攻めに耐えきれない領地のクリーチャーは、耐えきれる手札のクリーチャーに交換する（交換の費用より、
// 取られる見込みの領地の価値のほうが大きい。守備評価が無いと、交換は費用の分だけ何もしないより悪かった。core#194）
func TestChoose_ExchangesTheCreatureThatCannotHoldItsTerritory(t *testing.T) {
	sturdy := cardtest.CreatureRef(t, 201) // HP 40
	// 領地が 1 つだけの場面（ほかの領地があると、費用の要らない移動でそのクリーチャーを動かす道が残るため）
	current := advanceUntil(t, func(current match.Match, by match.ParticipantIndex) bool {
		return current.Phase == match.PhaseTerritoryCommanding && current.TerritoryCount(by) == 1 && slices.ContainsFunc(current.ExchangeChoices(), func(choice match.ExchangeChoice) bool {
			return current.Participants[by].Hand[choice.HandIndex] == sturdy
		})
	})
	by, _ := current.AwaitingParticipant()
	var position board.Position
	for _, choice := range current.ExchangeChoices() {
		if current.Participants[by].Hand[choice.HandIndex] == sturdy {
			position = choice.Position
		}
	}
	// AT 0 で、移動の侵略で勝って逃げる道も外す
	current = withCreatureAt(t, current, position, 0, 1)
	// 土地のレベルを 1 に戻し、地形効果で守りきれる場面を外す（たどり着く場面は対戦の進みしだいで、レベル 5 の土地で地形効果 +50 に
	// なり、交換しなくても守れて落ちたことがある。core#185）
	current.LandLevels = slices.DeleteFunc(slices.Clone(current.LandLevels), func(land match.LandLevel) bool { return land.Position == position })
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	// 交換だけを払えるようにし（レベルアップ・属性の変更で地形効果を足す道を外す）、相手の攻めを AT 20 のクリーチャー 1 枚にする
	current.Participants[by].Magic = 20
	for i := range current.Participants {
		if i != by.Int() {
			current.Participants[i].Hand = []card.Ref{cardtest.CreatureRef(t, 203)}
		}
	}

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		exchange, ok := cmd.(*match.ExchangeCreatureCommand)
		require.True(t, ok)
		require.Equal(t, position, exchange.Position)
	}
}

// 守る NPC は、攻める側が選んだアイテム（戦闘が始まるまで伏せる）を見ずに選ぶ。攻める側が選んだもの以外が同じなら、同じ守り方を選ぶ（core#185）
func TestChoose_DefenseDoesNotDependOnTheAttackersConcealedChoice(t *testing.T) {
	// 対戦の進みで、守る側がアイテムを選べ、攻める側がアイテムを選んだ場面を何か所か集める
	for nth := 1; nth <= 10; nth++ {
		seen := 0
		armed := advanceUntil(t, func(current match.Match, _ match.ParticipantIndex) bool {
			if current.Phase != match.PhaseDefending || current.Invasion == nil || current.Invasion.AttackerItem == nil || len(current.ItemChoices()) == 0 {
				return false
			}
			seen++
			return seen == nth
		})
		by, _ := armed.AwaitingParticipant()
		unarmed := armed
		invasion := *armed.Invasion
		invasion.AttackerItem = nil
		unarmed.Invasion = &invasion

		withItem, err := npcdecision.Choose(armed, by, rand.New(rand.NewPCG(1, 1)))
		require.NoError(t, err)
		withoutItem, err := npcdecision.Choose(unarmed, by, rand.New(rand.NewPCG(1, 1)))
		require.NoError(t, err)

		require.Equal(t, withItem, withoutItem)
	}
}

// 3×3 の外周の輪に、真ん中の縦の道 (1,0)-(1,1)-(1,2) を足したボード。(1,0) と (1,2) が分かれ道になる
func forkBoard(t *testing.T) match.Board {
	t.Helper()
	ringed := ringBoard(t)
	ringed.Tiles = append(append([]board.Tile(nil), ringed.Tiles...), boardtest.Tile(t, 1, 1, "land", "fire"))
	ringed.Connections = append(append([]board.Connection(nil), ringed.Connections...), boardtest.Connection(t, 1, 0, 1, 1), boardtest.Connection(t, 1, 1, 1, 2))
	return ringed
}

// 行き先は、止まった後の一番よい行動まで進めた点で選ぶ。残り 1 歩で、強い守り手の他人の領地（通行料を払うしかない）と空き地に分かれるなら、空き地へ行く
func TestChoose_ChoosesThePathWhoseStopIsBetter(t *testing.T) {
	stops := func(current match.Match, by match.ParticipantIndex) (enemy, vacant board.Position, ok bool) {
		var foundEnemy, foundVacant bool
		for _, to := range current.PathChoices() {
			land := slices.ContainsFunc(current.Board.Tiles, func(tile board.Tile) bool { return tile.Position == to && tile.Kind == board.TileKindLand })
			switch {
			case ownedByOther(current, by, to):
				enemy, foundEnemy = to, true
			case land:
				if _, occupied := current.TerritoryAt(to); !occupied {
					vacant, foundVacant = to, true
				}
			}
		}
		return enemy, vacant, foundEnemy && foundVacant
	}
	current := advanceUntilOn(t, forkBoard(t), func(current match.Match, by match.ParticipantIndex) bool {
		_, _, ok := stops(current, by)
		return current.Phase == match.PhaseChoosingPath && current.RemainingSteps == 1 && ok
	})
	by, _ := current.AwaitingParticipant()
	enemy, vacant, _ := stops(current, by)
	current = withCreatureAt(t, current, enemy, 500, 500)

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, &match.ChoosePathCommand{By: by, Path: []board.Position{vacant}}, cmd)
	}
}

// まだ通っていないチェックポイントは、通ったときのボーナスが 0 でも、周回のボーナスの見込みで選ぶ。残り 1 歩で、チェックポイントと
// 何も起きない空き地（置ける手札も魔力も無い）に分かれるなら、チェックポイントへ行く
func TestChoose_ChoosesThePathThroughACheckpointNotYetPassed(t *testing.T) {
	checkpoint := boardtest.Position(t, 2, 2)
	current := advanceUntilOn(t, forkBoard(t), func(current match.Match, by match.ParticipantIndex) bool {
		if current.Phase != match.PhaseChoosingPath || current.RemainingSteps != 1 || len(current.PathChoices()) != 2 {
			return false
		}
		if !slices.Contains(current.PathChoices(), checkpoint) || slices.Contains(current.Participants[by].PassedCheckpoints, checkpoint) {
			return false
		}
		return !slices.ContainsFunc(current.PathChoices(), func(to board.Position) bool {
			_, occupied := current.TerritoryAt(to)
			return occupied
		})
	})
	by, _ := current.AwaitingParticipant()
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Hand = nil
	current.Participants[by].Magic = 0
	current.Rules.CheckpointBonus = 0

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, &match.ChoosePathCommand{By: by, Path: []board.Position{checkpoint}}, cmd)
	}
}

// 目標の魔力に届いていれば、拠点を通って勝つ道を選ぶ。まだ通っていないチェックポイントを通る道（周回のボーナスの見込みが付く）より
// 先に選ぶ（勝ちに点を足さず、勝って終わる行き先も総魔力だけで比べて、チェックポイントの道を選んでいた。2026-11-26 オーナー。core#211）
func TestChoose_ChoosesThePathThatWinsThroughTheBase(t *testing.T) {
	checkpoint := boardtest.Position(t, 2, 2)
	// 拠点 (0, 0) へは (0, 2) → (0, 1) → (0, 0) の 3 歩
	toBase := boardtest.Position(t, 0, 2)
	current := advanceUntilOn(t, forkBoard(t), func(current match.Match, by match.ParticipantIndex) bool {
		return current.Phase == match.PhaseChoosingPath && current.RemainingSteps == 3 &&
			slices.Contains(current.PathChoices(), toBase) && slices.Contains(current.PathChoices(), checkpoint) &&
			!slices.Contains(current.Participants[by].PassedCheckpoints, checkpoint)
	})
	by, _ := current.AwaitingParticipant()
	// 今の総魔力で目標に届いている。チェックポイントの道は周回のボーナスの見込みが大きい
	current.Rules.TargetMagic = current.TotalMagics()[by.Int()]
	current.Rules.LapBonus = 5000

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, &match.ChoosePathCommand{By: by, Path: []board.Position{toBase}}, cmd)
	}
}

// チェックポイントをすべて通ったら、拠点へ近づく行き先を選ぶ（今の目で拠点に届かなくても）。残り 1 歩で、(1, 0) から真ん中の (1, 1) と
// 右の (2, 0) に分かれ、どちらに止まっても何も起きないなら、来たマスへ戻らずに数えて拠点に近い (1, 1) へ行く（(1, 1) からは
// (1, 2) → (0, 2) → (0, 1) → 拠点の 4 歩、(2, 0) からは 6 歩。2026-11-26 オーナー。core#212）
func TestChoose_HeadsToTheBaseAfterPassingEveryCheckpoint(t *testing.T) {
	center := boardtest.Position(t, 1, 1)
	current, by := atTheForkNextToTheBase(t, false)

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, &match.ChoosePathCommand{By: by, Path: []board.Position{center}}, cmd)
	}
}

// 拠点へ近づくより、大きな損を避ける。拠点に近い (1, 1) が相手のレベル 3 の領地（通行料を払うしかない）なら、遠い (2, 0) の空き地へ行く
func TestChoose_AvoidsAHighRivalLandEvenIfItIsCloserToTheBase(t *testing.T) {
	center, right := boardtest.Position(t, 1, 1), boardtest.Position(t, 2, 0)
	current, by := atTheForkNextToTheBase(t, true)
	current = withCreatureAt(t, current, center, 500, 500)
	current = withLandLevel(current, center, 3)

	for seed := range uint64(8) {
		cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(seed, seed)))

		require.NoError(t, err)
		require.Equal(t, &match.ChoosePathCommand{By: by, Path: []board.Position{right}}, cmd)
	}
}

// 拠点の隣 (1, 0) で、拠点から来て残り 1 歩、行き先が真ん中 (1, 1) と右 (2, 0) に分かれる場面。チェックポイントはすべて通っていて、
// 右に止まっても何も起きない（置ける手札も魔力も無い）。rivalCenter なら真ん中は相手の領地、そうでなければ空き地
func atTheForkNextToTheBase(t *testing.T, rivalCenter bool) (match.Match, match.ParticipantIndex) {
	t.Helper()
	fork, base := boardtest.Position(t, 1, 0), boardtest.Position(t, 0, 0)
	center, right := boardtest.Position(t, 1, 1), boardtest.Position(t, 2, 0)
	current := advanceUntilOn(t, forkBoard(t), func(current match.Match, by match.ParticipantIndex) bool {
		participant := current.Participants[by]
		if current.Phase != match.PhaseChoosingPath || current.RemainingSteps != 1 || participant.Position != fork ||
			participant.Previous == nil || *participant.Previous != base {
			return false
		}
		if _, occupied := current.TerritoryAt(right); occupied {
			return false
		}
		if rivalCenter {
			return ownedByOther(current, by, center)
		}
		_, occupied := current.TerritoryAt(center)
		return !occupied
	})
	by, _ := current.AwaitingParticipant()
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Hand = nil
	current.Participants[by].Magic = 0
	current.Participants[by].PassedCheckpoints = []board.Position{boardtest.Position(t, 2, 2)}
	return current, by
}

// 分かれ道では、先の分かれ道の行き先もつなげて、止まるマスまでの並びを 1 回で送る（分かれ道に着くたびに先読みし直さない）
func TestChoose_SendsThePathToTheStopAtOnce(t *testing.T) {
	current := advanceUntilOn(t, forkBoard(t), func(current match.Match, by match.ParticipantIndex) bool {
		if current.Phase != match.PhaseChoosingPath {
			return false
		}
		// 先にもう 1 つ分かれ道があるとき
		for _, to := range current.PathChoices() {
			events, err := match.Decide(current, &match.ChoosePathCommand{By: by, Path: []board.Position{to}}, startedAt, rand.New(rand.NewPCG(0, 0)))
			if err != nil {
				return false
			}
			var state match.State = current
			for _, event := range events {
				if state, err = match.Evolve(state, event); err != nil {
					return false
				}
			}
			if after, ok := state.(match.Match); ok && after.Phase == match.PhaseChoosingPath {
				return true
			}
		}
		return false
	})
	by, _ := current.AwaitingParticipant()

	cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))
	require.NoError(t, err)
	events, err := match.Decide(current, cmd, startedAt, rand.New(rand.NewPCG(0, 0)))
	require.NoError(t, err)
	var state match.State = current
	for _, event := range events {
		state, err = match.Evolve(state, event)
		require.NoError(t, err)
	}

	require.NotEqual(t, match.PhaseChoosingPath, state.(match.Match).Phase)
}

// 同じカードが 2 枚ある手札の、どちらを置いても点は同じ
func placingWithTwinCards(t *testing.T) (match.Match, match.ParticipantIndex) {
	t.Helper()
	current := advanceUntil(t, func(current match.Match, _ match.ParticipantIndex) bool {
		return current.Phase == match.PhasePlacing && len(current.PlaceChoices()) > 0 && len(current.ActionChoices()) == 2
	})
	by, _ := current.AwaitingParticipant()
	twin := cardtest.CreatureRef(t, 201)
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Hand = []card.Ref{twin, twin}
	require.Equal(t, []int{0, 1}, current.PlaceChoices())
	return current, by
}

func TestChoose_ChoosesEvenlyAmongCandidatesWithTheSameScore(t *testing.T) {
	current, by := placingWithTwinCards(t)

	chosen := map[int]bool{}
	for _, drawn := range []int{0, 1} {
		cmd, err := npcdecision.Choose(current, by, matchtest.NewSequenceRandom(drawn))

		require.NoError(t, err)
		place, ok := cmd.(*match.PlaceCreatureCommand)
		require.True(t, ok)
		chosen[place.HandIndex] = true
	}
	require.Equal(t, map[int]bool{0: true, 1: true}, chosen)
}

func TestChoose_IgnoresCriteriaWeightedZero(t *testing.T) {
	current, by := placingWithTwinCards(t)
	tests := []struct {
		name    string
		weights npcmindset.CriterionWeights
		draws   []int
		kinds   map[string]bool
	}{
		// 3 つの候補（配置 2 つと終わり）が同じ点になり、均等に選ばれる
		{name: "all_zero", weights: weightsOnly(), draws: []int{0, 1, 2}, kinds: map[string]bool{"*match.PlaceCreatureCommand": true, "*match.EndTurnCommand": true}},
		// 領地の数だけを見れば、置くほうが必ず選ばれる
		{name: "only_territory_count", weights: weightsOnly(npcmindset.CriterionTerritoryCount), draws: []int{0, 1}, kinds: map[string]bool{"*match.PlaceCreatureCommand": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chosen := map[string]bool{}
			for _, drawn := range tt.draws {
				cmd, err := npcdecision.Choose(withMindset(current, by, npcmindset.DefaultActionWeights(), tt.weights), by, matchtest.NewSequenceRandom(drawn))

				require.NoError(t, err)
				chosen[kindOf(cmd)] = true
			}
			require.Equal(t, tt.kinds, chosen)
		})
	}
}

// 重みの種類は、点の付かない段階（ここでは振る段階）だけで効く。採点する段階では、種類の重みが 0 でも点の高い候補を選ぶ
func TestChoose_ScoredPhasesIgnoreWeightsOfActionKinds(t *testing.T) {
	current := advanceUntil(t, func(current match.Match, _ match.ParticipantIndex) bool {
		return current.Phase == match.PhasePlacing && len(current.PlaceChoices()) > 0 && len(current.ActionChoices()) == 2
	})
	by, _ := current.AwaitingParticipant()

	current = withMindset(current, by, npcmindset.ActionWeights{}, npcmindset.DefaultCriterionWeights())

	cmd, err := npcdecision.Choose(current, by, matchtest.NewSequenceRandom(0))

	require.NoError(t, err)
	require.Equal(t, "*match.PlaceCreatureCommand", kindOf(cmd))
}

// 候補を試すために当てた状態は、元の状態を変えない（match.Evolve が参照型を壊さない前提を、ここで固める）
func TestChoose_DoesNotChangeTheCurrentState(t *testing.T) {
	phases := []match.Phase{match.PhasePlacing, match.PhaseInvading, match.PhaseAttacking, match.PhaseDefending, match.PhaseTerritoryCommanding, match.PhaseEnding}
	for _, phase := range phases {
		t.Run(string(phase), func(t *testing.T) {
			current := advanceUntil(t, func(current match.Match, _ match.ParticipantIndex) bool { return current.Phase == phase })
			by, _ := current.AwaitingParticipant()
			before, err := json.Marshal(current)
			require.NoError(t, err)

			_, err = npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))

			require.NoError(t, err)
			after, err := json.Marshal(current)
			require.NoError(t, err)
			require.JSONEq(t, string(before), string(after))
		})
	}
}

// 指定した基準だけ重みが 1 で、ほかは 0 の重み
func weightsOnly(criteria ...npcmindset.Criterion) npcmindset.CriterionWeights {
	weights := npcmindset.CriterionWeights{}
	for _, criterion := range criteria {
		weights[criterion] = 1
	}
	return weights
}

// 重みは参加者に写した思考パターンから読むので、重みを変えるテストは、写しを変えた参加者で対戦を作る
// （対戦の途中から変えるテストは、この関数で NPC の参加者の写しだけを差し替える）
// 振る段階で、ダメージのスペルを使え、相手の領地がある状態。手札をダメージのスペルと AT 30 のクリーチャーだけにし（ほかのスペルと比べないため）、
// 盤面のクリーチャーをどれも倒せず取れない HP にしてから、相手の領地を 1 つ返す
func rollingWithDamageSpell(t *testing.T) (match.Match, match.ParticipantIndex, board.Position) {
	t.Helper()
	damage := cardtest.Ref(t, card.SpellEntityType, 403)
	current := advanceUntil(t, func(current match.Match, by match.ParticipantIndex) bool {
		if current.Phase != match.PhaseRolling || current.SpellUsed || current.Participants[by].Magic < 30 {
			return false
		}
		return slices.Contains(current.Participants[by].Hand, damage) && slices.ContainsFunc(current.Territories, func(territory match.Territory) bool {
			return ownedByOther(current, by, territory.Position)
		})
	})
	by, _ := current.AwaitingParticipant()
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Hand = []card.Ref{damage, cardtest.CreatureRef(t, 201)}
	var target board.Position
	for _, territory := range current.Territories {
		current = withCreatureAt(t, current, territory.Position, 0, 500)
		if ownedByOther(current, by, territory.Position) {
			target = territory.Position
		}
	}
	return current, by, target
}

func TestChoose_UsesADamageSpellThatDestroysARivalCreature(t *testing.T) {
	current, by, target := rollingWithDamageSpell(t)
	current = withCreatureAt(t, current, target, 0, 20)

	cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))

	require.NoError(t, err)
	require.Equal(t, &match.UseSpellCommand{By: by, HandIndex: 0, TargetPosition: &target}, cmd)
}

// 倒せなくても、ダメージで相手の領地が手札で一番強い攻め（AT 30）で取れるようになるなら使う（守備評価の裏返し。2026-11-19 オーナー）
func TestChoose_UsesADamageSpellThatLetsTheHandTakeARivalTerritory(t *testing.T) {
	current, by, target := rollingWithDamageSpell(t)
	territory, _ := current.TerritoryAt(target)
	// HP と地形効果の合計が 45（攻めの 30 では取れない）で、20 減って 25（取れる）。HP は 20 より多く、倒れない
	hitPoints := 45 - current.TerrainBonus(territory)
	require.Greater(t, hitPoints, 20)
	current = withCreatureAt(t, current, target, 0, hitPoints)
	// スペルのコストちょうどにし、使った後にこのターンで侵略する魔力を残さない（このターンの先読みでなく、取れるようになった分で選ぶのを見るため）
	current.Participants[by].Magic = 30

	cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))

	require.NoError(t, err)
	require.Equal(t, &match.UseSpellCommand{By: by, HandIndex: 0, TargetPosition: &target}, cmd)
}

// 倒せず取れるようにもならないダメージは、コストの分だけ振るより悪い
func TestChoose_RollsInsteadOfADamageSpellThatChangesNothing(t *testing.T) {
	current, by, _ := rollingWithDamageSpell(t)

	cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))

	require.NoError(t, err)
	require.Equal(t, &match.RollCommand{By: by}, cmd)
}

// 輪のボードで、直前のマスに戻らずに進んだ 1 マス先と 2 マス先
func aheadOnRing(current match.Match, by match.ParticipantIndex) (next, afterNext board.Position, ok bool) {
	step := func(from board.Position, previous *board.Position) (board.Position, bool) {
		for _, connection := range current.Board.Connections {
			neighbor := connection.A
			switch from {
			case connection.A:
				neighbor = connection.B
			case connection.B:
			default:
				continue
			}
			if previous == nil || neighbor != *previous {
				return neighbor, true
			}
		}
		return board.Position{}, false
	}
	participant := current.Participants[by]
	if participant.Previous == nil {
		return board.Position{}, board.Position{}, false
	}
	next, ok = step(participant.Position, participant.Previous)
	if !ok {
		return board.Position{}, board.Position{}, false
	}
	from := participant.Position
	afterNext, ok = step(next, &from)
	return next, afterNext, ok
}

// 振れば 1 マス先のレベル 3 の強い守り手の他人の領地に止まって通行料を払い、自分の目を 2 に固定すれば 2 マス先の空き地に止まって配置できるなら、
// 固定する（避けたい領地がレベル 3 以上なので、深く読んで比べる。core#208）
func TestChoose_FixesOwnDiceToAvoidAHighRivalLand(t *testing.T) {
	fixed := cardtest.Ref(t, card.SpellEntityType, 402) // 目を 2 に固定する
	current := advanceUntil(t, func(current match.Match, by match.ParticipantIndex) bool {
		if current.Phase != match.PhaseRolling || current.SpellUsed || !slices.Contains(current.Participants[by].Hand, fixed) {
			return false
		}
		next, afterNext, ok := aheadOnRing(current, by)
		if !ok || !ownedByOther(current, by, next) {
			return false
		}
		_, occupied := current.TerritoryAt(afterNext)
		return !occupied && slices.ContainsFunc(current.Board.Tiles, func(tile board.Tile) bool { return tile.Position == afterNext && tile.Kind == board.TileKindLand })
	})
	by, _ := current.AwaitingParticipant()
	next, _, _ := aheadOnRing(current, by)
	current = withCreatureAt(t, current, next, 500, 500)
	current = withLandLevel(current, next, 3)
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Hand = []card.Ref{fixed, cardtest.CreatureRef(t, 201)}
	current.Participants[by].Magic = 1000
	// 振れば必ず 1 マス進む
	current.Rules.DiceMin, current.Rules.DiceMax = 1, 1

	cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))

	require.NoError(t, err)
	require.Equal(t, &match.UseSpellCommand{By: by, HandIndex: 0, Target: &by}, cmd)
}

// 目を固定しても止まれるマスに効き目が無ければ（狙う土地も避けたい土地もレベル 3 未満）、深く読まずに振る（core#208）
func TestChoose_RollsWithoutFixingWhenNoStopIsWorthIt(t *testing.T) {
	fixed := cardtest.Ref(t, card.SpellEntityType, 402) // 目を 2 に固定する
	current := advanceUntil(t, func(current match.Match, by match.ParticipantIndex) bool {
		if current.Phase != match.PhaseRolling || current.SpellUsed || !slices.Contains(current.Participants[by].Hand, fixed) {
			return false
		}
		next, afterNext, ok := aheadOnRing(current, by)
		if !ok || !ownedByOther(current, by, next) {
			return false
		}
		_, occupied := current.TerritoryAt(afterNext)
		return !occupied && slices.ContainsFunc(current.Board.Tiles, func(tile board.Tile) bool { return tile.Position == afterNext && tile.Kind == board.TileKindLand })
	})
	by, _ := current.AwaitingParticipant()
	next, _, _ := aheadOnRing(current, by)
	current = withCreatureAt(t, current, next, 500, 500)
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Hand = []card.Ref{fixed, cardtest.CreatureRef(t, 201)}
	current.Participants[by].Magic = 1000
	current.Rules.DiceMin, current.Rules.DiceMax = 1, 1

	cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))

	require.NoError(t, err)
	require.Equal(t, &match.RollCommand{By: by}, cmd)
}

// 相手が固定の目で止まりうるマスがどれもレベル 3 以上の自分の領地なら、その相手の目を固定する（core#208）
func TestChoose_FixesARivalDiceToLandOnOwnHighLand(t *testing.T) {
	fixed := cardtest.Ref(t, card.SpellEntityType, 402) // 目を 2 に固定する
	// 輪なので、相手が 2 の目で止まれるのは 2 マス先だけ。そこが自分の領地で、ほかの相手の 2 マス先ではない場面
	trap := func(current match.Match, by match.ParticipantIndex) (match.ParticipantIndex, board.Position, bool) {
		var found []match.ParticipantIndex
		var target board.Position
		for i := range current.Participants {
			rival := matchtest.Index(t, i)
			if rival == by {
				continue
			}
			if _, afterNext, ok := aheadOnRing(current, rival); ok && !ownedByOther(current, by, afterNext) {
				if _, occupied := current.TerritoryAt(afterNext); occupied {
					found, target = append(found, rival), afterNext
				}
			}
		}
		if len(found) != 1 {
			return 0, board.Position{}, false
		}
		for i := range current.Participants {
			if rival := matchtest.Index(t, i); rival != by && rival != found[0] {
				if _, afterNext, ok := aheadOnRing(current, rival); ok && afterNext == target {
					return 0, board.Position{}, false
				}
			}
		}
		return found[0], target, true
	}
	current := advanceUntil(t, func(current match.Match, by match.ParticipantIndex) bool {
		if current.Phase != match.PhaseRolling || current.SpellUsed || !slices.Contains(current.Participants[by].Hand, fixed) {
			return false
		}
		_, _, ok := trap(current, by)
		return ok
	})
	by, _ := current.AwaitingParticipant()
	rival, target, _ := trap(current, by)
	current = withLandLevel(current, target, 3)
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Hand = []card.Ref{fixed}
	current.Participants[by].Magic = 1000

	cmd, err := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))

	require.NoError(t, err)
	require.Equal(t, &match.UseSpellCommand{By: by, HandIndex: 0, Target: &rival}, cmd)
}

// 土地のレベルを置き換えた写し
func withLandLevel(current match.Match, position board.Position, level int) match.Match {
	levels := slices.DeleteFunc(slices.Clone(current.LandLevels), func(land match.LandLevel) bool { return land.Position == position })
	landLevel := match.LandLevel{Position: position, Level: level}
	current.LandLevels = append(levels, landLevel)
	return current
}

func withMindset(current match.Match, by match.ParticipantIndex, weights npcmindset.ActionWeights, criterionWeights npcmindset.CriterionWeights) match.Match {
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	npc := *current.Participants[by].Participant.NPC
	npc.Mindset.ActionWeights = weights
	npc.Mindset.CriterionWeights = criterionWeights
	current.Participants[by].Participant.NPC = &npc
	return current
}

func TestChoose_RejectsParticipantsThatAreNotNPCs(t *testing.T) {
	current := advanceUntil(t, func(current match.Match, _ match.ParticipantIndex) bool { return current.Phase == match.PhaseRolling })
	by, _ := current.AwaitingParticipant()
	current.Participants = append([]match.ParticipantState(nil), current.Participants...)
	current.Participants[by].Participant = match.NewPlayerParticipant(playertest.ID(t, 1), avatartest.ID(t, 2), decktest.ID(t, 3), nil)

	_, notNPC := npcdecision.Choose(current, by, rand.New(rand.NewPCG(1, 1)))
	_, outOfRange := npcdecision.Choose(current, matchtest.Index(t, 9), rand.New(rand.NewPCG(1, 1)))

	require.ErrorIs(t, notNPC, npcdecision.ErrNotNPC)
	require.ErrorIs(t, outOfRange, npcdecision.ErrNotNPC)
}
