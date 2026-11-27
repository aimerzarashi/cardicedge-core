// NPC の判断。対戦の状態と選べるものから、NPC が送るコマンドを 1 つ選ぶ（選ぶ重みは、NPC の参加者に写した思考パターン npcmindset から読む）。
// 決まり（できるか）は match の Decide と選択肢（ActionChoices 等）だけが持ち、ここは選べるものの中から選ぶだけにする
// （決まりを NPC の側に書き写さないため。設計メモ「NPC の考え方」）
package npcdecision

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 引く・捨てる・振る前は、山札の順とサイコロ（隠れた情報）で結果が変わり、後の状態を当てると先に見ることになるので、当てた後の状態では
// 採点せず、種類ごとの重みで選ぶ。それ以外（配置・侵略・攻める・守る・手放す・領地コマンド・終わり）は、候補ごとに採点基準で点を付けて選ぶ（scoreCandidates）。
// 分かれ道の行き先は目が出た後で隠れた情報を見ないので、止まった後の一番よい行動まで進めた点で選ぶ（choosePath。core#191）。
// 振る前は、出る目をすべて同じ重さで数えた平均で採点する（chooseBeforeRoll。core#143）。
// 段階で分けるのは、点の付く段階と付かない段階が混ざらないようにするため
func scored(phase match.Phase) bool {
	switch phase {
	case match.PhaseDrawing, match.PhaseDiscarding, match.PhaseRolling:
		return false
	default:
		return true
	}
}

// 点の付かない段階では、操作を待っている参加者が今選べる行動の種類から、重みに比例して 1 つを選び、その種類の対象は均等に選ぶ（2026-11-17 オーナー。
// core#179・core#187）。選べるものを全部 1 列に並べて引かないのは、候補の多い種類（レベルアップ・移動等）ばかりが選ばれないようにするため。
// 重みがどれも同じなら完全ランダム。
// 重みは引数で受けず、NPC の参加者に写した思考パターンから読む（studio のマスタを直接読むと、記録したイベントだけで同じ対戦を再生できなくなるため）
func Choose(current match.Match, by match.ParticipantIndex, random match.Random) (match.Command, error) {
	if by.Int() >= len(current.Participants) || current.Participants[by].Participant.NPC == nil {
		return nil, fmt.Errorf("npcdecision: participant %d: %w", by, ErrNotNPC)
	}
	mindset := current.Participants[by].Participant.NPC.Mindset
	actions := current.ActionChoices()
	if len(actions) == 0 {
		return nil, fmt.Errorf("npcdecision: no action choices: %w", match.ErrInvalidState)
	}
	if current.Phase == match.PhaseChoosingPath {
		return choosePath(current, by, mindset.CriterionWeights, random)
	}
	// 完全ランダム型は、ほかの段階と同じく点を付けず、今までどおり種類ごとの重みで選ぶ（後回しにしたスペルも選べるように。core#179）
	if current.Phase == match.PhaseRolling && !allZero(mindset.CriterionWeights) {
		return chooseBeforeRoll(current, by, mindset.CriterionWeights, random)
	}
	if scored(current.Phase) {
		candidates, err := candidatesOf(current, by, actions)
		if err != nil {
			return nil, err
		}
		scores, err := scoreCandidates(current, current, by, candidates, mindset.CriterionWeights, newLapBoard(current.Board), random)
		if err != nil {
			return nil, err
		}
		return pickBest(candidates, scores, random), nil
	}
	action := chooseAction(actions, mindset.ActionWeights, random)
	cmd, ok := command(current, by, action, random)
	if !ok {
		return nil, fmt.Errorf("npcdecision: no targets for action %q: %w", action, match.ErrInvalidState)
	}
	return cmd, nil
}

// 重みの合計から 1 つ引き、並びの順に重みを積んで当たった種類を選ぶ。選べる種類の重みがすべて 0 なら均等に選ぶ
// （通行料を払うしか選べない場面で払うの重みが 0 でも、止まらないようにするため）
func chooseAction(actions []matchaction.Action, weights npcmindset.ActionWeights, random match.Random) matchaction.Action {
	total := 0
	for _, action := range actions {
		total += weights[action].Int()
	}
	if total == 0 {
		return actions[random.IntN(len(actions))]
	}
	drawn := random.IntN(total)
	for _, action := range actions {
		drawn -= weights[action].Int()
		if drawn < 0 {
			return action
		}
	}
	return actions[len(actions)-1]
}

func pick[T any](random match.Random, choices []T) (T, bool) {
	if len(choices) == 0 {
		var zero T
		return zero, false
	}
	return choices[random.IntN(len(choices))], true
}

// 種類ごとに対象を選んでコマンドを作る。一覧にある種類なら対象は空でない（match の ActionChoices の決まり）ので、
// 空なら false を返して誤りにする
func command(current match.Match, by match.ParticipantIndex, action matchaction.Action, random match.Random) (match.Command, bool) {
	switch action {
	case matchaction.ActionDrawCard:
		return &match.DrawCommand{By: by}, true
	case matchaction.ActionDiscardCard:
		// 捨てる手札には選択肢の関数が無い（手札のどれでも捨てられる）
		hand := current.Participants[by].Hand
		if len(hand) == 0 {
			return nil, false
		}
		return &match.DiscardCommand{By: by, HandIndex: random.IntN(len(hand))}, true
	case matchaction.ActionUseSpell:
		choice, ok := pick(random, current.SpellChoices())
		if !ok {
			return nil, false
		}
		cmd := &match.UseSpellCommand{By: by, HandIndex: choice.HandIndex}
		if target, ok := pick(random, choice.Targets); ok {
			cmd.Target = &target
		}
		if position, ok := pick(random, choice.TargetPositions); ok {
			cmd.TargetPosition = &position
		}
		return cmd, true
	case matchaction.ActionRollDice:
		return &match.RollCommand{By: by}, true
	case matchaction.ActionChoosePath:
		to, ok := pick(random, current.PathChoices())
		return &match.ChoosePathCommand{By: by, Path: []board.Position{to}}, ok
	case matchaction.ActionPlaceCreature:
		handIndex, ok := pick(random, current.PlaceChoices())
		return &match.PlaceCreatureCommand{By: by, HandIndex: handIndex}, ok
	case matchaction.ActionInvadeTerritory:
		handIndex, ok := pick(random, current.InvadeChoices())
		return &match.InvadeCommand{By: by, HandIndex: handIndex}, ok
	case matchaction.ActionPayToll:
		return &match.PayTollCommand{By: by}, true
	case matchaction.ActionLevelUpLand:
		choice, ok := pick(random, current.LevelUpChoices())
		return &match.LevelUpLandCommand{By: by, Position: choice.Position, Level: choice.Level}, ok
	case matchaction.ActionExchangeCreature:
		choice, ok := pick(random, current.ExchangeChoices())
		return &match.ExchangeCreatureCommand{By: by, Position: choice.Position, HandIndex: choice.HandIndex}, ok
	case matchaction.ActionChangeLandElement:
		choice, ok := pick(random, current.ElementChangeChoices())
		return &match.ChangeLandElementCommand{By: by, Position: choice.Position, Element: choice.Element}, ok
	case matchaction.ActionMoveCreature:
		choice, ok := pick(random, current.MoveChoices())
		return &match.MoveCreatureCommand{By: by, From: choice.From, To: choice.To}, ok
	case matchaction.ActionAttackWithItem:
		handIndex, ok := pick(random, current.ItemChoices())
		return &match.AttackCommand{By: by, ItemHandIndex: &handIndex}, ok
	case matchaction.ActionAttackWithoutItem:
		return &match.AttackCommand{By: by}, true
	case matchaction.ActionDefendWithItem:
		handIndex, ok := pick(random, current.ItemChoices())
		return &match.DefendCommand{By: by, ItemHandIndex: &handIndex}, ok
	case matchaction.ActionDefendWithoutItem:
		return &match.DefendCommand{By: by}, true
	case matchaction.ActionUseCreatureAsItem:
		handIndex, ok := pick(random, current.CreatureAsItemChoices())
		return &match.UseCreatureAsItemCommand{By: by, HandIndex: handIndex}, ok
	case matchaction.ActionRelinquishTerritory:
		position, ok := pick(random, current.RelinquishChoices())
		return &match.RelinquishTerritoryCommand{By: by, Position: position}, ok
	case matchaction.ActionEndTurn:
		return &match.EndTurnCommand{By: by}, true
	default:
		return nil, false
	}
}

// 戦闘が決まるまでの先読みを、乱数のぶれをならすために何回当てるか。戦闘にならない候補は 1 回。値は全員 NPC の対戦で見て決める
const battleSamples = 8

// 振る前に、出る目ごとに止まった後まで先読みするときの戦闘の見積もりの回数。目の数だけ先読みが増えるので減らす（8 回だと振る前の 1 手が
// 0.7 秒を超えた。core#143）
const rollLookaheadBattleSamples = 2

// 分かれ道で、止まった後まで先読みするときの戦闘の見積もりの回数。止まりうる場所ごとに見積もるので、振る前の先読みと同じく減らす
// （8 回だと、自分の領地の多い終盤に 1 手が数秒かかった。止まった後に戦うかは、着いてから battleSamples 回で決め直すので、変わるのは
// どのルートを選ぶかだけ。2026-11-25 オーナー。core#208）
const pathLookaheadBattleSamples = 2

// 候補を当てた後の状態の値。採点基準の 3 つと、全員に同じ重みで損に数える上手さの 2 つ（性格で変えないので思考パターンの重みに持たない。core#191）
type outcome struct {
	ownTotalMagic   float64
	rivalTotalMagic float64 // 相手の平均
	territoryCount  float64
	// 周回の進み（lapProgress）。判断を始めたときから新しく通ったチェックポイント 1 つにつき、周回のボーナスの見込みをチェックポイントの数で
	// 割った額。自分の総魔力の重みで数える（周回のボーナスはいずれ自分の総魔力になり、どの思考パターンにも値打ちがあるので、重みを分けない）。
	// これが無いと、通ったときのチェックポイントのボーナスしか点に出ず、空き地に止まるルートを選んでチェックポイントを後回しにし、周回の
	// ボーナスを取る効率が落ちていた（2026-11-25 オーナー。core#204）
	lapProgress float64
	// 周回の近さ（lapApproach）。止まったマスから、次に向かう所（まだ通っていないチェックポイントの一番近い所。そろっていれば拠点）
	// への近さ。向かう先で得るもの（チェックポイントは周回のボーナスの見込みをチェックポイントの数で割った額、拠点は周回のボーナス）に、
	// 着くまでの手数で減る割合を掛けた額。自分の総魔力の重みで数える。周回の進みは通ったときにしか付かず、先読みは今の 1 手で止まるところ
	// までなので、今の目で届かない所へ近づく値打ちが点に出なかった。格子の盤では毎手その場の得に引かれ、チェックポイントを 3 つそろえたまま
	// 拠点に戻らずに終わる NPC がいた（2026-11-26 オーナー。core#212）
	lapApproach float64
	// クリーチャーの消耗（attrition）。自分の領地のクリーチャーが、判断を始めたときより弱った割合 × その領地の価値。今は HP の減りだけ（AT の低下・副作用は、
	// 起こす効果を作るときに足す）。これが無いと、負けた移動の侵略は費用も無く元の領地に戻るので点の上でただになり、何もしないと同点のくじで選ばれていた
	attrition float64
	// 空けた土地。判断を始めたときにレベル 2 以上だった自分の領地が空いたら、その価値（レベルが土地に残り、次に置いた人がただで引き継ぐため）
	vacated float64
	// 守備評価（defense）。自分の領地のうち、相手の手札で一番強い攻めに耐えきれないものの価値の合計。消耗と空けた土地だけでは、
	// 高い土地を守るクリーチャーを交換する・強いクリーチャーを価値の高い土地に置く良し悪しが点に出なかったため（core#194）
	defense float64
	// 勝ち（won）。対戦が終わって自分が勝者に入っていれば 1（戦闘の見積もりでは勝つ見込み）。採点基準とは別に、どの差よりも大きい点
	// （winScore）を足す。勝ちは思考パターンの好みでなく対戦の目的なので、重みによらない。これが無いと、目標の魔力に届いて拠点を通れば
	// 勝つ道も総魔力だけで比べ、周回のボーナスの見込みが付くチェックポイントの道を選んで、勝たずに歩き回っていた（2026-11-26 オーナー。
	// core#211）
	won float64
}

// 勝ちに足す点。採点基準の点（魔力の額 × 重み 100 まで）の差より十分に大きく、見込みを掛けて足し合わせても float64 で桁があふれない値
const winScore = 1e12

func (o outcome) plus(other outcome, rate float64) outcome {
	return outcome{
		ownTotalMagic:   o.ownTotalMagic + other.ownTotalMagic*rate,
		rivalTotalMagic: o.rivalTotalMagic + other.rivalTotalMagic*rate,
		territoryCount:  o.territoryCount + other.territoryCount*rate,
		lapProgress:     o.lapProgress + other.lapProgress*rate,
		lapApproach:     o.lapApproach + other.lapApproach*rate,
		attrition:       o.attrition + other.attrition*rate,
		vacated:         o.vacated + other.vacated*rate,
		defense:         o.defense + other.defense*rate,
		won:             o.won + other.won*rate,
	}
}

// origin は判断を始めたときの状態（消耗と空けた土地は、そこから変わった分を数える）
func outcomeOf(origin, state match.Match, by match.ParticipantIndex, laps *lapBoard) outcome {
	var result outcome
	// 価値は領地ごとに引かず 1 回で数え、総魔力にも使う（領地ごとに引くと連鎖を数え直し、先読みで重かった。core#207）
	values := state.TerritoryValues()
	totals := state.TotalMagicsOf(values)
	for i, total := range totals {
		if i == by.Int() {
			result.ownTotalMagic = float64(total)
			continue
		}
		result.rivalTotalMagic += float64(total) / float64(len(totals)-1)
	}
	result.territoryCount = float64(state.TerritoryCount(by))
	result.lapProgress = lapProgressOf(origin, state, by)
	result.lapApproach = laps.approach(state, by)
	for _, territory := range state.Territories {
		if owner, ok := state.TerritoryOwner(territory); !ok || owner != by {
			continue
		}
		now, ok := state.PlacedCreature(territory.Creature)
		if !ok {
			continue
		}
		before, ok := origin.PlacedCreature(territory.Creature)
		if !ok {
			continue
		}
		if lost := before.HitPoints.Int() - now.HitPoints.Int(); lost > 0 {
			result.attrition += float64(lost) / float64(now.Base.HitPoints.Int()) * float64(values[territory.Position])
		}
	}
	for _, territory := range origin.Territories {
		if owner, ok := origin.TerritoryOwner(territory); !ok || owner != by || origin.LandLevel(territory.Position) < 2 {
			continue
		}
		if _, still := state.TerritoryAt(territory.Position); !still {
			result.vacated += float64(origin.TerritoryValue(territory))
		}
	}
	result.defense = defenseLoss(state, by, values)
	if state.Phase == match.PhaseEnded && state.Result != nil && slices.Contains(state.Result.Winners, by) {
		result.won = 1
	}
	return result
}

// 守る強さは、今の HP ＋ 地形効果（属性が合えば土地のレベルの分）で見る。手札の防具・援護は数えない（全員 NPC の対戦で、
// 手札に防具があっても守った戦闘の 8 割以上を取られていて、数えると守れない土地を守れると見誤り、数えないほうが強かった。
// 侵略する側は勝てると見込んだときにしか攻めないため）。攻めの強さは、相手ごとの手札のクリーチャーの AT ＋ その相手の手札で
// 一番強い武器の AT の増減の、相手全員での一番大きい値。サイコロの届く範囲で相手を絞らない（絞る形はまだ試していない）。
// 取られる見込みを割合にせず価値をまるごと損に数えるのは、割合（0.3）にすると効き目が無くなったため（core#194）
func defenseLoss(state match.Match, by match.ParticipantIndex, values map[board.Position]int) float64 {
	threat := strongestThreat(state, by)
	loss := 0.0
	for _, territory := range state.Territories {
		if owner, ok := state.TerritoryOwner(territory); !ok || owner != by {
			continue
		}
		placed, ok := state.PlacedCreature(territory.Creature)
		if !ok {
			continue
		}
		if placed.HitPoints.Int()+state.TerrainBonus(territory) <= threat {
			loss += float64(values[territory.Position])
		}
	}
	return loss
}

func strongestThreat(state match.Match, by match.ParticipantIndex) int {
	specs := state.CardSpecs()
	threat := 0
	for i, participant := range state.Participants {
		if i == by.Int() {
			continue
		}
		weapon := strongestWeapon(specs, participant.Hand)
		for _, ref := range participant.Hand {
			if spec, ok := specs[ref]; ok && spec.Creature != nil {
				threat = max(threat, spec.Creature.Attack.Int()+weapon)
			}
		}
	}
	return threat
}

// 上書き・倍率は数えない（値が範囲や相手の属性で決まり、守る側から一つに決められないため。見本の武器は増減だけ）
func strongestWeapon(specs map[card.Ref]match.CardSpec, hand []card.Ref) int {
	best := 0
	for _, ref := range hand {
		spec, ok := specs[ref]
		if !ok || spec.Item == nil {
			continue
		}
		total := 0
		for _, e := range spec.Item.Effects {
			if e.AttackModifier != nil {
				total += e.AttackModifier.Value.Int()
			}
		}
		best = max(best, total)
	}
	return best
}

// 点。採点基準の値（額）に重みを掛けて足し、上手さの分を引く。0〜1 にそろえない（npcmindset.Criterion の理由）。
// 重みがすべて 0 なら上手さも数えず 0 にする（すべての候補が同じ点になり均等に選ぶ、完全ランダム型を保つため。core#179）
func score(state match.Match, o outcome, weights npcmindset.CriterionWeights) float64 {
	won := o.won * winScore
	if allZero(weights) {
		return won
	}
	return won + float64(weights[npcmindset.CriterionOwnTotalMagic].Int())*(o.ownTotalMagic+o.lapProgress+o.lapApproach) -
		float64(weights[npcmindset.CriterionRivalTotalMagic].Int())*o.rivalTotalMagic +
		float64(weights[npcmindset.CriterionTerritoryCount].Int())*o.territoryCount*float64(state.Rules.BaseLandValue) -
		o.attrition - o.vacated - o.defense
}

// 判断を始めたときから新しく通ったチェックポイントの分の、周回のボーナスの見込み（outcome.lapProgress）。周回を終えたら印が消えるので、
// その後に通った分だけを数える（終えた周回のボーナスは魔力に入っている）
func lapProgressOf(origin, state match.Match, by match.ParticipantIndex) float64 {
	checkpoints := 0
	for _, tile := range state.Board.Tiles {
		if tile.Kind == board.TileKindCheckpoint {
			checkpoints++
		}
	}
	if checkpoints == 0 {
		return 0
	}
	before, after := origin.Participants[by], state.Participants[by]
	passed := len(after.PassedCheckpoints) - len(before.PassedCheckpoints)
	if after.Laps > before.Laps {
		passed = len(after.PassedCheckpoints)
	}
	if passed <= 0 {
		return 0
	}
	return float64(passed) * float64(state.LapBonus(by)) / float64(checkpoints)
}

// 周回の近さの大きさと、1 手（出る目の平均の歩数）ごとに残る割合。近づいたときの点が、着いたとき（周回の進み・周回のボーナス）を超えない
// よう、大きさは 1 以下、割合は 1 未満にする。値は NPC どうしの対戦で比べて決めた（大きさ 0.5・1 × 割合 0.5・0.8。格子の盤ではどれも
// 周回が約 2.3 倍・勝ちが約 2 倍になり、この組は見本の周回の盤でも勝ち・総魔力が前とほぼ同じで、大きな損（レベル 3 以上の土地の
// 通行料）の増えが一番小さかった。2026-11-26 オーナー。core#212）
const (
	lapApproachScale = 1.0
	lapApproachDecay = 0.8
)

// 周回の近さ（outcome.lapApproach）
func (guides *lapBoard) approach(state match.Match, by match.ParticipantIndex) float64 {
	if len(guides.checkpoints) == 0 || !guides.hasBase {
		return 0
	}
	participant := state.Participants[by]
	// まだ通っていないチェックポイントの印（i 番目のチェックポイントが i 番目のビット）。0 ならそろっていて、向かう先は拠点
	var remaining uint64
	for i, checkpoint := range guides.checkpoints {
		if !slices.Contains(participant.PassedCheckpoints, checkpoint) {
			remaining |= 1 << i
		}
	}
	lapBonus := float64(state.LapBonus(by))
	gain := lapBonus / float64(len(guides.checkpoints))
	if remaining == 0 {
		gain = lapBonus
	}
	steps, ok := guides.of(remaining).stepsFrom(participant.Position, participant.Previous)
	if !ok {
		return 0
	}
	perTurn := float64(state.Rules.DiceMin+state.Rules.DiceMax) / 2
	return gain * lapApproachScale * math.Pow(lapApproachDecay, float64(steps)/perTurn)
}

// 盤面の向かう先（targets）までの歩数の表。来たマスへは戻らない（駒の決まり）ので、マスと来たマスの組ごとに持つ（マスだけで数えると、
// 輪の盤ですぐ後ろのチェックポイントを 1 歩と数え、届かない近さに引かれて相手の高い土地に止まる損が増えた）。隣どうしのつながりと、
// 転送円・橋の対を 1 歩に数える。先読みは 1 手で点を数十万回付けるので、点を付けるたびに数えず、1 回の判断の中で向かう先の組ごとに
// 1 回だけ作る（lapBoard。点ごとに数えると、格子の盤で 1 手の最大が 33 秒になった。core#212）
type lapGuide struct {
	next  map[board.Position][]board.Position
	goal  map[board.Position]bool
	steps map[lapGuideState]int
}

// at にいて、came から来た
type lapGuideState struct {
	at, came board.Position
}

// 1 回の判断（NPC の 1 手）の中で使う、盤面のチェックポイントと拠点の場所と、向かう先の組ごとの表。判断の始まりに作って、判断が終われば
// 捨てる（対戦・判断をまたいで共有しない。ボードの ID で見分けて共有すると、正しさを「同じ ID なら同じ形」という前提に預け、判断が
// それまでに処理したものに左右される。2026-11-26 オーナー。core#212）。判断の中は 1 つの流れで進むので、ふつうの map で持つ
type lapBoard struct {
	board       match.Board
	checkpoints []board.Position
	base        board.Position
	hasBase     bool
	// まだ通っていないチェックポイントの印 → 表（チェックポイントが無くなれば拠点への表）
	guides map[uint64]*lapGuide
}

func newLapBoard(matchBoard match.Board) *lapBoard {
	built := &lapBoard{board: matchBoard, guides: map[uint64]*lapGuide{}}
	for _, tile := range matchBoard.Tiles {
		switch tile.Kind {
		case board.TileKindCheckpoint:
			built.checkpoints = append(built.checkpoints, tile.Position)
		case board.TileKindBase:
			built.base, built.hasBase = tile.Position, true
		}
	}
	return built
}

// まだ通っていないチェックポイントの印 remaining の表（無ければ作る）
func (b *lapBoard) of(remaining uint64) *lapGuide {
	if found, ok := b.guides[remaining]; ok {
		return found
	}
	targets := []board.Position{b.base}
	if remaining != 0 {
		targets = nil
		for i, checkpoint := range b.checkpoints {
			if remaining&(1<<i) != 0 {
				targets = append(targets, checkpoint)
			}
		}
	}
	guide := newLapGuide(b.board, targets)
	b.guides[remaining] = guide
	return guide
}

// 向かう先から逆にたどって、すべての組の歩数を数える
func newLapGuide(matchBoard match.Board, targets []board.Position) *lapGuide {
	guide := &lapGuide{next: map[board.Position][]board.Position{}, goal: map[board.Position]bool{}, steps: map[lapGuideState]int{}}
	for _, connection := range matchBoard.Connections {
		guide.next[connection.A] = append(guide.next[connection.A], connection.B)
		guide.next[connection.B] = append(guide.next[connection.B], connection.A)
	}
	for _, pair := range matchBoard.Pairs {
		guide.next[pair.A] = append(guide.next[pair.A], pair.B)
		guide.next[pair.B] = append(guide.next[pair.B], pair.A)
	}
	var queue []lapGuideState
	for _, target := range targets {
		guide.goal[target] = true
		for _, came := range guide.next[target] {
			state := lapGuideState{at: target, came: came}
			guide.steps[state] = 0
			queue = append(queue, state)
		}
	}
	for len(queue) > 0 {
		reached := queue[0]
		queue = queue[1:]
		// reached は came から at へ 1 歩進んだところ。その前は came にいて、at 以外のマスから来ていた
		for _, before := range guide.next[reached.came] {
			if before == reached.at {
				continue
			}
			state := lapGuideState{at: reached.came, came: before}
			if _, seen := guide.steps[state]; !seen {
				guide.steps[state] = guide.steps[reached] + 1
				queue = append(queue, state)
			}
		}
	}
	return guide
}

// from にいて previous から来たときの、向かう先までの一番少ない歩数
func (g *lapGuide) stepsFrom(from board.Position, previous *board.Position) (int, bool) {
	if g.goal[from] {
		return 0, true
	}
	if previous != nil {
		steps, ok := g.steps[lapGuideState{at: from, came: *previous}]
		return steps, ok
	}
	best, found := 0, false
	for _, to := range g.next[from] {
		if steps, ok := g.steps[lapGuideState{at: to, came: from}]; ok && (!found || steps+1 < best) {
			best, found = steps+1, true
		}
	}
	return best, found
}

func allZero(weights npcmindset.CriterionWeights) bool {
	for _, weight := range weights {
		if weight.Int() != 0 {
			return false
		}
	}
	return true
}

// 候補ごとに、今の状態の写しにコマンドを当てた後の状態で測る（決まりを NPC の側に書き写さないため）。
// match.Evolve は変えるスライスと map を先に Clone してから変えるので、Match の値のまま渡せば元の状態は変わらない（テストで確かめる）。
// Decide に渡す now はイベントの発生時刻にしか使われず、ここで出すイベントは捨てるので、ゼロ値でよい
func scoreCandidates(origin, current match.Match, by match.ParticipantIndex, candidates []match.Command, weights npcmindset.CriterionWeights, laps *lapBoard, random match.Random) ([]float64, error) {
	if current.Phase == match.PhaseDefending {
		return scoreDefenses(origin, current, by, candidates, weights, laps, random)
	}
	scores := make([]float64, len(candidates))
	for i, candidate := range candidates {
		measured, err := measure(origin, current, by, candidate, weights, laps, battleSamples, random)
		if err != nil {
			return nil, err
		}
		scores[i] = score(current, measured, weights)
	}
	return scores, nil
}

// 守る側のアイテムの選び。攻める側が選んだアイテムは戦闘が始まるまで伏せる決まりなので（core#185）、状態にある攻める側の選びを見ずに、
// 攻める側が選べたもの（アイテム・援護・出さない）のうち自分に一番悪いものを出されたと考えて測る（今の先読みの「相手は自分に一番悪い
// 手を選ぶ」と同じ考え。攻める側は出さないと考える案は、守りが甘くなるので採らなかった。2026-11-27 オーナー）
func scoreDefenses(origin, current match.Match, by match.ParticipantIndex, candidates []match.Command, weights npcmindset.CriterionWeights, laps *lapBoard, random match.Random) ([]float64, error) {
	alternatives, err := attackerAlternatives(current)
	if err != nil {
		return nil, err
	}
	scores := make([]float64, len(candidates))
	for i, candidate := range candidates {
		for j, alternative := range alternatives {
			measured, err := measure(origin, alternative, by, candidate, weights, laps, battleSamples, random)
			if err != nil {
				return nil, err
			}
			value := score(current, measured, weights)
			if j == 0 || value < scores[i] {
				scores[i] = value
			}
		}
	}
	return scores, nil
}

// 守る段階の状態から、攻める側の選びを外して選び直したときの守る段階の状態（攻める側が選べたものごと）
func attackerAlternatives(current match.Match) ([]match.Match, error) {
	if current.Invasion == nil {
		return nil, fmt.Errorf("npcdecision: no invasion to defend: %w", match.ErrInvalidState)
	}
	attacking := current
	invasion := *current.Invasion
	invasion.AttackerItem = nil
	attacking.Invasion = &invasion
	attacking.Phase = match.PhaseAttacking
	attacker, ok := attacking.CurrentParticipant()
	if !ok {
		return nil, fmt.Errorf("npcdecision: no attacker: %w", match.ErrInvalidState)
	}
	var alternatives []match.Match
	for _, option := range battleOptions(attacking, attacker) {
		after, err := apply(attacking, option, rand.New(rand.NewPCG(0, 0)))
		if err != nil {
			return nil, err
		}
		alternatives = append(alternatives, after)
	}
	return alternatives, nil
}

// 候補 1 つを当てた後の値。戦闘になる候補は、戦闘の乱数の違う先読みを samples 回当てて平均する
func measure(origin, current match.Match, by match.ParticipantIndex, cmd match.Command, weights npcmindset.CriterionWeights, laps *lapBoard, samples int, random match.Random) (outcome, error) {
	if !inBattleChoice(current) {
		after, err := apply(current, cmd, rand.New(rand.NewPCG(0, 0)))
		if err != nil {
			return outcome{}, err
		}
		if !inBattleChoice(after) {
			return outcomeOf(origin, after, by, laps), nil
		}
	}
	var total outcome
	for range samples {
		// 選択肢どうしを同じ乱数の列で比べるため、乱数の元から種だけ引く
		seed := uint64(random.IntN(1 << 30))
		after, err := apply(current, cmd, rand.New(rand.NewPCG(seed, seed)))
		if err != nil {
			return outcome{}, err
		}
		settled, err := settle(origin, after, by, weights, laps, seed)
		if err != nil {
			return outcome{}, err
		}
		total = total.plus(outcomeOf(origin, settled, by, laps), 1.0/float64(samples))
	}
	return total, nil
}

func inBattleChoice(current match.Match) bool {
	return current.Phase == match.PhaseAttacking || current.Phase == match.PhaseDefending
}

func apply(current match.Match, cmd match.Command, random match.Random) (match.Match, error) {
	events, err := match.Decide(current, cmd, time.Time{}, random)
	if err != nil {
		return match.Match{}, fmt.Errorf("npcdecision: candidate %T is rejected: %w", cmd, err)
	}
	var state match.State = current
	for _, event := range events {
		state, err = match.Evolve(state, event)
		if err != nil {
			return match.Match{}, fmt.Errorf("npcdecision: candidate %T cannot be applied: %w", cmd, err)
		}
	}
	return state.(match.Match), nil
}

// 戦闘のアイテムを選ぶ段階にいる間、選ぶ人の選べるもの（アイテム・援護・出さない）を当て、戦闘が決まるまで進める。
// 自分が選ぶ番なら自分の点が一番よくなるもの、相手が選ぶ番なら自分の点が一番悪くなるものを選ぶ（相手の手札は見えている前提）
func settle(origin, current match.Match, by match.ParticipantIndex, weights npcmindset.CriterionWeights, laps *lapBoard, seed uint64) (match.Match, error) {
	if !inBattleChoice(current) {
		return current, nil
	}
	chooser, _ := current.AwaitingParticipant()
	var best match.Match
	var bestScore float64
	found := false
	for _, option := range battleOptions(current, chooser) {
		after, err := apply(current, option, rand.New(rand.NewPCG(seed, seed)))
		if err != nil {
			return match.Match{}, err
		}
		settled, err := settle(origin, after, by, weights, laps, seed)
		if err != nil {
			return match.Match{}, err
		}
		value := score(settled, outcomeOf(origin, settled, by, laps), weights)
		if !found || (chooser == by && value > bestScore) || (chooser != by && value < bestScore) {
			best, bestScore, found = settled, value, true
		}
	}
	if !found {
		return match.Match{}, fmt.Errorf("npcdecision: no battle options: %w", match.ErrInvalidState)
	}
	return best, nil
}

func battleOptions(current match.Match, by match.ParticipantIndex) []match.Command {
	var options []match.Command
	attacking := current.Phase == match.PhaseAttacking
	for _, handIndex := range current.ItemChoices() {
		if attacking {
			options = append(options, &match.AttackCommand{By: by, ItemHandIndex: &handIndex})
		} else {
			options = append(options, &match.DefendCommand{By: by, ItemHandIndex: &handIndex})
		}
	}
	for _, handIndex := range current.CreatureAsItemChoices() {
		options = append(options, &match.UseCreatureAsItemCommand{By: by, HandIndex: handIndex})
	}
	if attacking {
		return append(options, &match.AttackCommand{By: by})
	}
	return append(options, &match.DefendCommand{By: by})
}

// 分かれ道の行き先ごとに、止まった後の一番よい行動まで進めた点で比べ、一番よい行き先を選ぶ（先の分かれ道も同じく進める）。
// 先の分かれ道で一番よかった行き先もつなげて、止まるマスまでの並びを 1 回で送る（分かれ道に着くたびに選び直すと、同じ先読みを分かれ道の
// 数だけ繰り返して重かった。2026-11-25 オーナー。core#204）。
// 先読みは止まったマスの行動まで（高い土地に止まりに行く・何度も削ってから取る調整はしない。2026-11-18 オーナー）
func choosePath(current match.Match, by match.ParticipantIndex, weights npcmindset.CriterionWeights, random match.Random) (match.Command, error) {
	ahead := newLookahead(current, by, weights, newLapBoard(current.Board), pathLookaheadBattleSamples, random)
	var candidates []match.Command
	var scores []float64
	for _, to := range current.PathChoices() {
		value, rest, err := ahead.pathValue(current, to)
		if err != nil {
			return nil, err
		}
		cmd := &match.ChoosePathCommand{By: by, Path: append([]board.Position{to}, rest...)}
		candidates, scores = append(candidates, cmd), append(scores, value)
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("npcdecision: no path choices: %w", match.ErrInvalidState)
	}
	return pickBest(candidates, scores, random), nil
}

// 1 つの判断の中の先読み。同じ状態からの先は同じ点になるので、状態ごとに 1 回だけ測って覚える（道を 1 本ずつたどると、格子のような
// 分かれ道の多い盤面で道の数だけ測り直し、振る前のサイコロのスペルの判断が 7 分を超えた。2026-11-25 オーナー。core#204）。
// 止まった後の点は、止まったマスでの行動（通った領地によらない）と、通った自分の領地ごとの領地コマンドに分けて測り、大きい方を取る。
// どの領地を通ったかの組みごとに測り直すと、領地の多い終盤で組みが爆発した（格子の盤で 1 手 174 秒。2026-11-25 オーナー。core#207）
type lookahead struct {
	origin  match.Match
	by      match.ParticipantIndex
	weights npcmindset.CriterionWeights
	laps    *lapBoard
	samples int
	random  match.Random
	nodes   map[string]*lookaheadNode
	// 浅く読む（通った領地のコマンドを数えない。サイコロのスペルの見積もりで使う。core#208）
	shallow bool
}

// 先読みの節。分かれ道か、止まったところ（番が終わった・対戦が終わったところも含む）
type lookaheadNode struct {
	state    match.Match
	fork     bool
	children []lookaheadEdge
	// 前に通った領地を使わないときの一番よい点（止まったところは止まったマスでの行動。分かれ道は、この先で通る領地のコマンドも含む）
	plain *lookaheadBest
	// 領地 T を前に通っていて、コマンドを使えるときの一番よい点（T へのコマンドだけ。使えなければ ok が false）
	commanded map[board.Position]*lookaheadBest
}

// 分かれ道の行き先 1 つと、そこまでに新しく通った自分の領地
type lookaheadEdge struct {
	to     board.Position
	node   *lookaheadNode
	passed []board.Position
}

// 一番よい点と、そのときの行き先（分かれ道のとき）。via は、その先で領地 via のコマンドを使う道を続けること
type lookaheadBest struct {
	value float64
	ok    bool
	to    board.Position
	via   *board.Position
}

func newLookahead(origin match.Match, by match.ParticipantIndex, weights npcmindset.CriterionWeights, laps *lapBoard, samples int, random match.Random) *lookahead {
	return &lookahead{origin: origin, by: by, weights: weights, laps: laps, samples: samples, random: random, nodes: map[string]*lookaheadNode{}}
}

// 行き先を当てた後の点と、その先の分かれ道で一番よい行き先の並び
func (l *lookahead) pathValue(current match.Match, to board.Position) (float64, []board.Position, error) {
	after, err := apply(current, &match.ChoosePathCommand{By: l.by, Path: []board.Position{to}}, rand.New(rand.NewPCG(0, 0)))
	if err != nil {
		return 0, nil, err
	}
	return l.value(after)
}

// 当てた後の状態の点（自分が選ぶ段階なら、その先の一番よい点）
func (l *lookahead) continuationValue(after match.Match) (float64, error) {
	value, _, err := l.value(after)
	return value, err
}

// 状態の点と、分かれ道ならそこから一番よい行き先の並び。これまでに通った自分の領地のコマンドも数える
func (l *lookahead) value(after match.Match) (float64, []board.Position, error) {
	node, err := l.node(after)
	if err != nil {
		return 0, nil, err
	}
	best, err := l.plain(node)
	if err != nil {
		return 0, nil, err
	}
	var via *board.Position
	for _, position := range l.passedToCount(after, 0) {
		commanded, err := l.commanded(node, position)
		if err != nil {
			return 0, nil, err
		}
		if commanded.ok && commanded.value > best.value {
			best, via = commanded, &position
		}
	}
	if via != nil {
		return best.value, l.followCommanded(node, *via), nil
	}
	return best.value, l.followPlain(node), nil
}

func (l *lookahead) node(state match.Match) (*lookaheadNode, error) {
	moving, err := state.MovingStateKey(l.by)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%t%s", state.Phase == match.PhaseChoosingPath, moving)
	if node, ok := l.nodes[key]; ok {
		return node, nil
	}
	node := &lookaheadNode{state: state, fork: state.Phase == match.PhaseChoosingPath, commanded: map[board.Position]*lookaheadBest{}}
	l.nodes[key] = node
	if node.fork {
		for _, to := range state.PathChoices() {
			after, err := apply(state, &match.ChoosePathCommand{By: l.by, Path: []board.Position{to}}, rand.New(rand.NewPCG(0, 0)))
			if err != nil {
				return nil, err
			}
			child, err := l.node(after)
			if err != nil {
				return nil, err
			}
			node.children = append(node.children, lookaheadEdge{to: to, node: child, passed: l.ownPassed(after, len(state.PassedPositions))})
		}
	}
	return node, nil
}

// 点に数える、通った自分の領地（浅く読むときは数えない）
func (l *lookahead) passedToCount(state match.Match, from int) []board.Position {
	return l.countable(l.ownPassed(state, from))
}

func (l *lookahead) countable(passed []board.Position) []board.Position {
	if l.shallow {
		return nil
	}
	return passed
}

// 通ったマス（from 番目から後）のうち、自分の領地（重ねない）
func (l *lookahead) ownPassed(state match.Match, from int) []board.Position {
	var passed []board.Position
	for _, position := range state.PassedPositions[min(from, len(state.PassedPositions)):] {
		territory, ok := state.TerritoryAt(position)
		if !ok || slices.Contains(passed, position) {
			continue
		}
		if owner, ok := state.TerritoryOwner(territory); ok && owner == l.by {
			passed = append(passed, position)
		}
	}
	return passed
}

func (l *lookahead) plain(node *lookaheadNode) (*lookaheadBest, error) {
	if node.plain != nil {
		return node.plain, nil
	}
	best := &lookaheadBest{}
	if node.fork {
		for _, edge := range node.children {
			value, err := l.plain(edge.node)
			if err != nil {
				return nil, err
			}
			candidate := &lookaheadBest{value: value.value, ok: true, to: edge.to}
			for _, position := range l.countable(edge.passed) {
				commanded, err := l.commanded(edge.node, position)
				if err != nil {
					return nil, err
				}
				if commanded.ok && commanded.value > candidate.value {
					candidate = &lookaheadBest{value: commanded.value, ok: true, to: edge.to, via: &position}
				}
			}
			if !best.ok || candidate.value > best.value {
				best = candidate
			}
		}
	} else {
		value, err := l.stopPlain(node.state)
		if err != nil {
			return nil, err
		}
		best = &lookaheadBest{value: value, ok: true}
	}
	node.plain = best
	return best, nil
}

func (l *lookahead) commanded(node *lookaheadNode, territory board.Position) (*lookaheadBest, error) {
	if best, ok := node.commanded[territory]; ok {
		return best, nil
	}
	best := &lookaheadBest{}
	if node.fork {
		for _, edge := range node.children {
			value, err := l.commanded(edge.node, territory)
			if err != nil {
				return nil, err
			}
			if value.ok && (!best.ok || value.value > best.value) {
				best = &lookaheadBest{value: value.value, ok: true, to: edge.to}
			}
		}
	} else {
		value, ok, err := l.stopCommanded(node.state, territory)
		if err != nil {
			return nil, err
		}
		best = &lookaheadBest{value: value, ok: ok}
	}
	node.commanded[territory] = best
	return best, nil
}

func (l *lookahead) followPlain(node *lookaheadNode) []board.Position {
	if !node.fork || node.plain == nil {
		return nil
	}
	edge := node.edge(node.plain.to)
	if node.plain.via != nil {
		return append([]board.Position{edge.to}, l.followCommanded(edge.node, *node.plain.via)...)
	}
	return append([]board.Position{edge.to}, l.followPlain(edge.node)...)
}

func (l *lookahead) followCommanded(node *lookaheadNode, territory board.Position) []board.Position {
	best := node.commanded[territory]
	if !node.fork || best == nil || !best.ok {
		return nil
	}
	edge := node.edge(best.to)
	return append([]board.Position{edge.to}, l.followCommanded(edge.node, territory)...)
}

func (n *lookaheadNode) edge(to board.Position) lookaheadEdge {
	for _, edge := range n.children {
		if edge.to == to {
			return edge
		}
	}
	return lookaheadEdge{}
}

// 止まったところの、前に通った領地を使わない点。自分が選ぶ段階でなければ、その状態の点。拠点・チェックポイントにちょうど止まったら、
// 通ったかによらずすべての領地のコマンドを選べるので、ここで全部を測る
func (l *lookahead) stopPlain(state match.Match) (float64, error) {
	awaiting, ok := state.AwaitingParticipant()
	// 目標の魔力に届いて拠点に入ると、その行き先で対戦が終わる（終わった後も待っている人は返るが、選べる行動は無い）
	if !ok || awaiting != l.by || !scored(state.Phase) || state.Phase == match.PhaseEnded {
		return score(state, outcomeOf(l.origin, state, l.by, l.laps), l.weights), nil
	}
	exact := l.stoppedOnBaseOrCheckpoint(state)
	if !exact {
		state = l.withPassed(state, nil)
	}
	candidates, err := candidatesOf(state, l.by, state.ActionChoices())
	if err != nil {
		return 0, err
	}
	best, found := 0.0, false
	for _, candidate := range candidates {
		if _, command := territoryOf(candidate); command && !exact {
			continue
		}
		measured, err := measure(l.origin, state, l.by, candidate, l.weights, l.laps, l.samples, l.random)
		if err != nil {
			return 0, err
		}
		if value := score(state, measured, l.weights); !found || value > best {
			best, found = value, true
		}
	}
	return best, nil
}

// 止まったところで、前に通った領地 territory のコマンドを使う一番よい点（使えるコマンドが無ければ false）
func (l *lookahead) stopCommanded(state match.Match, territory board.Position) (float64, bool, error) {
	awaiting, ok := state.AwaitingParticipant()
	if !ok || awaiting != l.by || !scored(state.Phase) || state.Phase == match.PhaseEnded || l.stoppedOnBaseOrCheckpoint(state) {
		return 0, false, nil
	}
	state = l.withPassed(state, []board.Position{territory})
	candidates, err := candidatesOf(state, l.by, state.ActionChoices())
	if err != nil {
		return 0, false, err
	}
	best, found := 0.0, false
	for _, candidate := range candidates {
		if position, command := territoryOf(candidate); !command || position != territory {
			continue
		}
		measured, err := measure(l.origin, state, l.by, candidate, l.weights, l.laps, l.samples, l.random)
		if err != nil {
			return 0, false, err
		}
		if value := score(state, measured, l.weights); !found || value > best {
			best, found = value, true
		}
	}
	return best, found, nil
}

// 通ったマスを置き換えた写し。止まったマスに行動が無いとき、領地コマンドを使える領地があれば段階は領地コマンドを選ぶ段階、
// 無ければ終わりの段階（match の stopPhase と同じ決まり）
func (l *lookahead) withPassed(state match.Match, passed []board.Position) match.Match {
	if state.Phase == match.PhaseTerritoryCommanding || state.Phase == match.PhaseEnding {
		state.Phase = match.PhaseEnding
		if len(passed) > 0 {
			state.Phase = match.PhaseTerritoryCommanding
		}
	}
	state.PassedPositions = passed
	return state
}

// 拠点かチェックポイントに、サイコロの目を使い切ってちょうど止まったか（match の stoppedOnBaseOrCheckpoint と同じ決まり）
func (l *lookahead) stoppedOnBaseOrCheckpoint(state match.Match) bool {
	if len(state.PassedPositions) == 0 || state.RemainingSteps > 0 {
		return false
	}
	position := state.Participants[l.by].Position
	for _, tile := range state.Board.Tiles {
		if tile.Position == position {
			return tile.Kind == board.TileKindBase || tile.Kind == board.TileKindCheckpoint
		}
	}
	return false
}

// 領地コマンドの候補なら、使う領地
func territoryOf(cmd match.Command) (board.Position, bool) {
	switch c := cmd.(type) {
	case *match.LevelUpLandCommand:
		return c.Position, true
	case *match.ExchangeCreatureCommand:
		return c.Position, true
	case *match.ChangeLandElementCommand:
		return c.Position, true
	case *match.MoveCreatureCommand:
		return c.From, true
	default:
		return board.Position{}, false
	}
}

// 振る前の候補（振る・スペル）を比べる。手札のスペルは、効果の種類ごとの判断（spellJudgeOf）に渡し、その先で効き目がある場面かを安く
// 見分けてから測る（スペルごとに特化した判断が要るため。振り分ける単位はカードの名前でなく効果の種類で、同じ効果で値の違うカードが
// マスタで増えても効くようにする。2026-11-25 オーナー。core#208）。目は振る前に分からないので、振った後は出る目をすべて同じ重さで数える
func chooseBeforeRoll(current match.Match, by match.ParticipantIndex, weights npcmindset.CriterionWeights, random match.Random) (match.Command, error) {
	roll := &match.RollCommand{By: by}
	laps := newLapBoard(current.Board)
	judging := &spellJudging{current: current, by: by, weights: weights, laps: laps, random: random, now: score(current, outcomeOf(current, current, by, laps), weights)}
	specs := current.CardSpecs()
	var judgments []spellJudgment
	for _, choice := range current.SpellChoices() {
		spec, ok := specs[current.Participants[by].Hand[choice.HandIndex]]
		if !ok || spec.Spell == nil {
			continue
		}
		judge := spellJudgeOf(spec.Spell.Effect)
		if judge == nil {
			continue
		}
		found, err := judge(judging, choice, spec.Spell.Effect)
		if err != nil {
			return nil, err
		}
		judgments = append(judgments, found...)
	}
	// 比べるものが無ければ、振った後を先読みしない（重いため）
	if len(judgments) == 0 {
		return roll, nil
	}
	// 振る点は、振った後を深く読んだときだけその平均。読まなければ 0 にし、ほかの候補は使う前と後の点の差で比べる
	base := 0.0
	if judging.base != nil {
		base = *judging.base
	}
	candidates, scores := []match.Command{roll}, []float64{base}
	for _, judgment := range judgments {
		value := judgment.value
		if judgment.relative {
			value += base
		}
		candidates, scores = append(candidates, judgment.cmd), append(scores, value)
	}
	return pickBest(candidates, scores, random), nil
}

// 振る前の 1 つの判断で、スペルの判断どうしが分け合うもの
type spellJudging struct {
	current match.Match
	by      match.ParticipantIndex
	weights npcmindset.CriterionWeights
	laps    *lapBoard
	random  match.Random
	// 使う前の点
	now float64
	// 普通に振ったときの、深く読んだ点の平均（要る判断があったときだけ読む）
	base *float64
	// 普通に振ったときの、浅く読んだ点の平均
	shallowBase *float64
}

// スペルを使う候補と点。relative なら、使う前と後の点の差（振る点に足して比べる）。そうでなければ、振った後まで読んだ点
type spellJudgment struct {
	cmd      match.Command
	value    float64
	relative bool
}

// 効果の種類ごとの判断。使う候補が無ければ空を返す
type spellJudge func(j *spellJudging, choice match.SpellChoice, spellEffect effect.SpellEffect) ([]spellJudgment, error)

// カードを引く（山札は隠れた情報で、手札の値打ちをまだ数えていない）は判断が無く、使わない（2026-11-19 オーナー。core#143）
func spellJudgeOf(spellEffect effect.SpellEffect) spellJudge {
	switch {
	case spellEffect.GainMagic != nil:
		return judgeDifference
	case spellEffect.Damage != nil:
		return judgeDifference
	case spellEffect.FixedDice != nil:
		return judgeFixedDice
	case spellEffect.MultipleDice != nil:
		return judgeMultipleDice
	default:
		return nil
	}
}

// 魔力を得る・ダメージ: 目の出方を変えないので、使う前と後の点の差で比べる（ダメージは対象の領地ごと）。倒せないダメージは点の差には
// 出ない（相手のクリーチャーの傷は数えていない）ので、守備評価の裏返しで、相手の領地が自分の手札で取れるようになった分を足す
// （2026-11-19 オーナー。採点全体に足さないのは、侵略に失敗して守り手を削っただけの手にも点が付き、削ってから取る調整（入れないと
// 決めた。2026-11-18 オーナー）になるため）。差を足すだけなので、得た魔力で止まった先の行動が変わる分は数えない
func judgeDifference(j *spellJudging, choice match.SpellChoice, spellEffect effect.SpellEffect) ([]spellJudgment, error) {
	var commands []match.Command
	if spellEffect.Damage != nil {
		for _, position := range choice.TargetPositions {
			commands = append(commands, &match.UseSpellCommand{By: j.by, HandIndex: choice.HandIndex, TargetPosition: &position})
		}
	} else {
		commands = append(commands, &match.UseSpellCommand{By: j.by, HandIndex: choice.HandIndex})
	}
	var judgments []spellJudgment
	for _, cmd := range commands {
		after, err := apply(j.current, cmd, rand.New(rand.NewPCG(0, 0)))
		if err != nil {
			return nil, err
		}
		value := score(after, outcomeOf(j.current, after, j.by, j.laps), j.weights) - j.now + newlyTakeable(j.current, after, j.by)
		judgments = append(judgments, spellJudgment{cmd: cmd, value: value, relative: true})
	}
	return judgments, nil
}

// 目の固定（ホーリーワード）。自分には、固定の目で止まれるマスに効き目があるときだけ、振った後まで深く読む。相手には、相手が固定の目で
// 止まりうるマスがどれもレベル 3 以上の自分の領地のとき（どの道でも踏む）だけ使う（2026-11-25 オーナー。core#208）
func judgeFixedDice(j *spellJudging, choice match.SpellChoice, _ effect.SpellEffect) ([]spellJudgment, error) {
	var judgments []spellJudgment
	for _, target := range choice.Targets {
		cmd := &match.UseSpellCommand{By: j.by, HandIndex: choice.HandIndex, Target: &target}
		after, err := apply(j.current, cmd, rand.New(rand.NewPCG(0, 0)))
		if err != nil {
			return nil, err
		}
		if target == j.by {
			worth, err := j.fixedDiceWorthUsing(after)
			if err != nil {
				return nil, err
			}
			// 自分に使う値打ちが無くても、相手に使う判断は続ける（ここで判断ごと終えて、対象の並びが自分 → 相手のときに相手に使う
			// 判断を飛ばしていた。core#212 で見つけた）
			if !worth {
				continue
			}
			if _, err := j.baseValue(); err != nil {
				return nil, err
			}
			value, err := rollValue(j.current, after, j.by, j.weights, j.laps, j.random)
			if err != nil {
				return nil, err
			}
			judgments = append(judgments, spellJudgment{cmd: cmd, value: value})
			continue
		}
		toll, trapped, err := j.trappedToll(after, target)
		if err != nil {
			return nil, err
		}
		if !trapped {
			continue
		}
		// 通行料は相手から自分へ移る（自分の総魔力に足し、相手の平均から引く）。使ったコストは使った後の点の差に出る
		gain := float64(j.weights[npcmindset.CriterionOwnTotalMagic].Int())*float64(toll) +
			float64(j.weights[npcmindset.CriterionRivalTotalMagic].Int())*float64(toll)/float64(max(1, len(j.current.Participants)-1))
		value := score(after, outcomeOf(j.current, after, j.by, j.laps), j.weights) - j.now + gain
		judgments = append(judgments, spellJudgment{cmd: cmd, value: value, relative: true})
	}
	return judgments, nil
}

// 固定の目で止まれるマスに、レベル 3 以上の自分の領地・レベル 3 以上で置ける空き地・まだ通っていないチェックポイント・周回を終えられる
// 拠点があるか、普通に振ると止まりうるレベル 3 以上の相手の領地を、固定の目なら避けられるか
func (j *spellJudging) fixedDiceWorthUsing(after match.Match) (bool, error) {
	fixed, err := stopsAfterRoll(after, j.by, nil)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(fixed, func(position board.Position) bool { return worthStopping(after, j.by, position) }) {
		return true, nil
	}
	if slices.ContainsFunc(fixed, func(position board.Position) bool { return rivalHighLand(after, j.by, position) }) {
		return false, nil
	}
	for _, face := range diceOutcomes(j.current, j.by) {
		normal, err := stopsAfterRoll(j.current, j.by, face.draws)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(normal, func(position board.Position) bool { return rivalHighLand(j.current, j.by, position) }) {
			return true, nil
		}
	}
	return false, nil
}

// 相手 target に目の固定を使った後、相手の番に振ったときに止まりうるマスがどれもレベル 3 以上の自分の領地なら、その中で一番安い通行料。
// 相手の番は、使った後の状態を相手の振る段階に置き換えて、match の決まり（Decide）で振って求める（止まるまでの決まりを書き写さないため）
func (j *spellJudging) trappedToll(after match.Match, target match.ParticipantIndex) (int, bool, error) {
	turn := slices.Index(after.TurnOrder, target)
	if turn < 0 {
		return 0, false, nil
	}
	their := after
	their.Turn = turn
	their.Phase = match.PhaseRolling
	their.RemainingSteps = 0
	their.PassedPositions = nil
	stops, err := stopsAfterRoll(their, target, nil)
	if err != nil || len(stops) == 0 {
		return 0, false, err
	}
	cheapest := 0
	for i, position := range stops {
		if !ownHighLand(after, j.by, position) {
			return 0, false, nil
		}
		territory, _ := after.TerritoryAt(position)
		if toll := after.TerritoryToll(territory); i == 0 || toll < cheapest {
			cheapest = toll
		}
	}
	return cheapest, true, nil
}

// 複数振る（フライ）を自分に。普通の目では届かない（最大の目より多い）歩数で止まれるマスに効き目があるときだけ考え、振った後は浅く
// 見積もる（止まったマスの行動だけ。戦闘の見積もりは 1 回で、通った領地のコマンドは数えない）。普通に振ったときも同じ浅さで比べる
// （2026-11-25 オーナー。core#208）
func judgeMultipleDice(j *spellJudging, choice match.SpellChoice, _ effect.SpellEffect) ([]spellJudgment, error) {
	if !slices.Contains(choice.Targets, j.by) {
		return nil, nil
	}
	cmd := &match.UseSpellCommand{By: j.by, HandIndex: choice.HandIndex, Target: &j.by}
	after, err := apply(j.current, cmd, rand.New(rand.NewPCG(0, 0)))
	if err != nil {
		return nil, err
	}
	worth := false
	for _, face := range diceOutcomes(after, j.by) {
		if sum := diceSum(after, face); sum <= after.Rules.DiceMax {
			continue
		}
		stops, err := stopsAfterRoll(after, j.by, face.draws)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(stops, func(position board.Position) bool { return worthStopping(after, j.by, position) }) {
			worth = true
			break
		}
	}
	if !worth {
		return nil, nil
	}
	normal, err := j.shallowBaseValue()
	if err != nil {
		return nil, err
	}
	value, err := shallowRollValue(j.current, after, j.by, j.weights, j.laps, j.random)
	if err != nil {
		return nil, err
	}
	return []spellJudgment{{cmd: cmd, value: value - normal, relative: true}}, nil
}

func (j *spellJudging) baseValue() (float64, error) {
	if j.base == nil {
		value, err := rollValue(j.current, j.current, j.by, j.weights, j.laps, j.random)
		if err != nil {
			return 0, err
		}
		j.base = &value
	}
	return *j.base, nil
}

func (j *spellJudging) shallowBaseValue() (float64, error) {
	if j.shallowBase == nil {
		value, err := shallowRollValue(j.current, j.current, j.by, j.weights, j.laps, j.random)
		if err != nil {
			return 0, err
		}
		j.shallowBase = &value
	}
	return *j.shallowBase, nil
}

// 振った目の合計（目 − 最小の目の並びから。複数振るときに使う）
func diceSum(current match.Match, face diceOutcome) int {
	sum := 0
	for _, draw := range face.draws {
		sum += draw + current.Rules.DiceMin
	}
	return sum
}

// 振る段階の who が draws の目で振ったときに止まりうるマス（分かれ道なら止まれるマスのすべて、無ければ止まったマス）
func stopsAfterRoll(current match.Match, who match.ParticipantIndex, draws []int) ([]board.Position, error) {
	after, err := apply(current, &match.RollCommand{By: who}, &drawnRandom{values: draws})
	if err != nil {
		return nil, err
	}
	if after.Phase == match.PhaseChoosingPath {
		return after.PathStops()
	}
	return []board.Position{after.Participants[who].Position}, nil
}

// 止まると効き目があるマス（サイコロのスペルの見分けに使う）
func worthStopping(state match.Match, by match.ParticipantIndex, position board.Position) bool {
	participant := state.Participants[by]
	for _, tile := range state.Board.Tiles {
		if tile.Position != position {
			continue
		}
		switch tile.Kind {
		case board.TileKindCheckpoint:
			return !slices.Contains(participant.PassedCheckpoints, position)
		case board.TileKindBase:
			return allCheckpointsPassed(state, participant)
		case board.TileKindLand:
			if ownHighLand(state, by, position) {
				return true
			}
			_, occupied := state.TerritoryAt(position)
			return !occupied && state.LandLevel(position) >= highLandLevel && canPlaceSomething(state, by)
		}
	}
	return false
}

// レベルの高い土地（サイコロのスペルの見分けで、狙う・避ける土地。2026-11-25 オーナー）
const highLandLevel = 3

func ownHighLand(state match.Match, by match.ParticipantIndex, position board.Position) bool {
	territory, ok := state.TerritoryAt(position)
	if !ok || state.LandLevel(position) < highLandLevel {
		return false
	}
	owner, ok := state.TerritoryOwner(territory)
	return ok && owner == by
}

func rivalHighLand(state match.Match, by match.ParticipantIndex, position board.Position) bool {
	territory, ok := state.TerritoryAt(position)
	if !ok || state.LandLevel(position) < highLandLevel {
		return false
	}
	owner, ok := state.TerritoryOwner(territory)
	return ok && owner != by
}

// 手札に、今の魔力で置けるクリーチャーがあるか
func canPlaceSomething(state match.Match, by match.ParticipantIndex) bool {
	specs := state.CardSpecs()
	participant := state.Participants[by]
	return slices.ContainsFunc(participant.Hand, func(ref card.Ref) bool {
		spec, ok := specs[ref]
		return ok && spec.Creature != nil && spec.Cost.Int() <= participant.Magic
	})
}

// すべてのチェックポイントに印を付けたか（match の allCheckpointsPassed と同じ決まり）
func allCheckpointsPassed(state match.Match, participant match.ParticipantState) bool {
	for _, tile := range state.Board.Tiles {
		if tile.Kind == board.TileKindCheckpoint && !slices.Contains(participant.PassedCheckpoints, tile.Position) {
			return false
		}
	}
	return true
}

// 振った後の点の、出る目の平均
func rollValue(origin, current match.Match, by match.ParticipantIndex, weights npcmindset.CriterionWeights, laps *lapBoard, random match.Random) (float64, error) {
	return averageRoll(newLookahead(origin, by, weights, laps, rollLookaheadBattleSamples, random), current, by)
}

// 振った後の点の、出る目の平均を浅く（止まったマスの行動だけ。戦闘の見積もりは 1 回で、通った領地のコマンドは数えない）
func shallowRollValue(origin, current match.Match, by match.ParticipantIndex, weights npcmindset.CriterionWeights, laps *lapBoard, random match.Random) (float64, error) {
	ahead := newLookahead(origin, by, weights, laps, 1, random)
	ahead.shallow = true
	return averageRoll(ahead, current, by)
}

func averageRoll(ahead *lookahead, current match.Match, by match.ParticipantIndex) (float64, error) {
	total := 0.0
	for _, face := range diceOutcomes(current, by) {
		after, err := apply(current, &match.RollCommand{By: by}, &drawnRandom{values: face.draws})
		if err != nil {
			return 0, err
		}
		value, err := ahead.continuationValue(after)
		if err != nil {
			return 0, err
		}
		total += value * face.weight
	}
	return total, nil
}

// 振るときに乱数の元から引く値（目 − 最小の目）の並びと、その合計が出る割合
type diceOutcome struct {
	draws  []int
	weight float64
}

// 出る目の合計ごとに 1 つずつ。進むのは合計の分なので、同じ合計の組みは 1 つにまとめる（複数振るとき、組みの数だけ先読みしないため）。
// 振り方は match の roll と同じ（続いているスペルの効果で、目の固定・複数の個数）
func diceOutcomes(current match.Match, by match.ParticipantIndex) []diceOutcome {
	count := 1
	if lasting := current.Participants[by].LastingSpellEffect; lasting != nil {
		switch {
		case lasting.Effect.FixedDice != nil:
			return []diceOutcome{{weight: 1}}
		case lasting.Effect.MultipleDice != nil:
			count = lasting.Effect.MultipleDice.Count.Int()
		}
	}
	faces := current.Rules.DiceMax - current.Rules.DiceMin + 1
	bySum := map[int]*diceOutcome{}
	var sums []int
	var walk func(draws []int, sum int, weight float64)
	walk = func(draws []int, sum int, weight float64) {
		if len(draws) == count {
			if outcome, ok := bySum[sum]; ok {
				outcome.weight += weight
				return
			}
			bySum[sum] = &diceOutcome{draws: slices.Clone(draws), weight: weight}
			sums = append(sums, sum)
			return
		}
		for face := range faces {
			walk(append(draws, face), sum+face, weight/float64(faces))
		}
	}
	walk(nil, 0, 1)
	outcomes := make([]diceOutcome, 0, len(sums))
	for _, sum := range sums {
		outcomes = append(outcomes, *bySum[sum])
	}
	return outcomes
}

// 決めた値を順に返す乱数の元（振る目を決めて先読みするため）。値を使い切ったら 0 を返す（振った後に乱数を引く決まりができても止めない）
type drawnRandom struct {
	values []int
	next   int
}

func (r *drawnRandom) IntN(n int) int {
	if r.next >= len(r.values) {
		return 0
	}
	value := r.values[r.next]
	r.next++
	return min(value, n-1)
}

func (r *drawnRandom) Shuffle(int, func(i, j int)) {}

// 相手の領地のうち、前は取れず、後に自分の手札で一番強い攻め（クリーチャーの AT ＋ 手札で一番強い武器）で取れるようになったものの価値の合計。
// 守備評価（defenseLoss）の裏返し。取れなくなった（倒して無くなった等）領地は引かない（倒した分は相手の総魔力の減りに出ていて、
// 引くと倒すより取れる見込みを残すほうがよく見えるため）
func newlyTakeable(before, after match.Match, by match.ParticipantIndex) float64 {
	total := 0.0
	for _, territory := range after.Territories {
		if owner, ok := after.TerritoryOwner(territory); !ok || owner == by || !takeable(after, by, territory) {
			continue
		}
		if was, ok := before.TerritoryAt(territory.Position); ok && takeable(before, by, was) {
			continue
		}
		total += float64(after.TerritoryValue(territory))
	}
	return total
}

func takeable(state match.Match, by match.ParticipantIndex, territory match.Territory) bool {
	specs := state.CardSpecs()
	hand := state.Participants[by].Hand
	weapon := strongestWeapon(specs, hand)
	attack := 0
	for _, ref := range hand {
		if spec, ok := specs[ref]; ok && spec.Creature != nil {
			attack = max(attack, spec.Creature.Attack.Int()+weapon)
		}
	}
	placed, ok := state.PlacedCreature(territory.Creature)
	return ok && placed.HitPoints.Int()+state.TerrainBonus(territory) <= attack
}

// 場面の候補を全部並べる。対象のある種類は、対象のすべての組みを並べる
func candidatesOf(current match.Match, by match.ParticipantIndex, actions []matchaction.Action) ([]match.Command, error) {
	var candidates []match.Command
	for _, action := range actions {
		switch action {
		case matchaction.ActionPlaceCreature:
			for _, handIndex := range current.PlaceChoices() {
				candidates = append(candidates, &match.PlaceCreatureCommand{By: by, HandIndex: handIndex})
			}
		case matchaction.ActionInvadeTerritory:
			for _, handIndex := range current.InvadeChoices() {
				candidates = append(candidates, &match.InvadeCommand{By: by, HandIndex: handIndex})
			}
		case matchaction.ActionPayToll:
			candidates = append(candidates, &match.PayTollCommand{By: by})
		case matchaction.ActionLevelUpLand:
			for _, choice := range current.LevelUpChoices() {
				candidates = append(candidates, &match.LevelUpLandCommand{By: by, Position: choice.Position, Level: choice.Level})
			}
		case matchaction.ActionExchangeCreature:
			for _, choice := range current.ExchangeChoices() {
				candidates = append(candidates, &match.ExchangeCreatureCommand{By: by, Position: choice.Position, HandIndex: choice.HandIndex})
			}
		case matchaction.ActionChangeLandElement:
			for _, choice := range current.ElementChangeChoices() {
				candidates = append(candidates, &match.ChangeLandElementCommand{By: by, Position: choice.Position, Element: choice.Element})
			}
		case matchaction.ActionMoveCreature:
			for _, choice := range current.MoveChoices() {
				candidates = append(candidates, &match.MoveCreatureCommand{By: by, From: choice.From, To: choice.To})
			}
		case matchaction.ActionAttackWithItem:
			for _, handIndex := range current.ItemChoices() {
				candidates = append(candidates, &match.AttackCommand{By: by, ItemHandIndex: &handIndex})
			}
		case matchaction.ActionAttackWithoutItem:
			candidates = append(candidates, &match.AttackCommand{By: by})
		case matchaction.ActionDefendWithItem:
			for _, handIndex := range current.ItemChoices() {
				candidates = append(candidates, &match.DefendCommand{By: by, ItemHandIndex: &handIndex})
			}
		case matchaction.ActionDefendWithoutItem:
			candidates = append(candidates, &match.DefendCommand{By: by})
		case matchaction.ActionUseCreatureAsItem:
			for _, handIndex := range current.CreatureAsItemChoices() {
				candidates = append(candidates, &match.UseCreatureAsItemCommand{By: by, HandIndex: handIndex})
			}
		case matchaction.ActionRelinquishTerritory:
			for _, position := range current.RelinquishChoices() {
				candidates = append(candidates, &match.RelinquishTerritoryCommand{By: by, Position: position})
			}
		case matchaction.ActionEndTurn:
			candidates = append(candidates, &match.EndTurnCommand{By: by})
		default:
			return nil, fmt.Errorf("npcdecision: action %q is not scored: %w", action, match.ErrInvalidState)
		}
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("npcdecision: no candidates: %w", match.ErrInvalidState)
	}
	return candidates, nil
}

// 点の一番高い候補のうち、均等に 1 つ選ぶ。底上げはしない
func pickBest(candidates []match.Command, scores []float64, random match.Random) match.Command {
	const tolerance = 1e-9
	top := slices.Max(scores)
	var best []match.Command
	for i, score := range scores {
		if top-score <= tolerance {
			best = append(best, candidates[i])
		}
	}
	return best[random.IntN(len(best))]
}
