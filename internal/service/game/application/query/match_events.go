package query

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/element"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/player"
)

// 対戦のイベントを版の順にすべて返す（イベントストアから読む）
type LoadMatchEventsFunc func(ctx context.Context, id match.ID) ([]match.Event, error)

// 差分の query が返すイベント。種類ごとの型で、見せないもの（山札の並び）は項目を持たない。
// 誰が（Participant）は Match.Participants の何番目か
type MatchEvent interface {
	Meta() MatchEventMeta
}

type MatchEventMeta struct {
	// 対戦の集約の版（抜けなく 1 から続く）
	Revision   int64
	OccurredAt time.Time
	Changes    MatchEventChanges
}

// このイベントで変わった、描画に要る値のうち、イベントの事実からは出せず core の決まりで決まるもの。
// 変わった分だけにするのは、イベントごとに全部を返すと盤面の広さの分だけ応答が膨らむため
type MatchEventChanges struct {
	// このイベントの後の段階。操作を待っていない間（始まる前・移動の途中）は nil
	Phase *MatchPhase
	// 総魔力が変わった参加者だけ
	TotalMagics []MatchTotalMagicChange
	// 価値・通行料・土地のレベル・連鎖の数のどれかが変わった領地だけ（できた順）
	TerritoryValues []MatchTerritoryValue
}

type MatchTotalMagicChange struct {
	Participant int
	TotalMagic  int
}

// 価値の根拠（土地のレベル・連鎖の数）も持つ。連鎖は保存せず数える値（core#128）で、増減のイベントが無いため、
// 再生で連鎖の増減と価値の理由を説明するにはここに持たせる（core#168）
type MatchTerritoryValue struct {
	Position   BoardPosition
	Value      int
	Toll       int
	Level      int
	ChainCount int
	// このイベントの前の連鎖の数。同じ連鎖に入っていなかった（配置した・奪った）なら nil。
	// 画面が前の版をたどって比べると、移動・交換でクリーチャーや位置が変わったときに取り違えるため、ここで決める
	PreviousChainCount *int
}

func (m MatchEventMeta) Meta() MatchEventMeta { return m }

// 始まった。参加者・盤面・ルールは対戦の状態の query で読む
type MatchCreatedEvent struct{ MatchEventMeta }

type MatchTurnOrderDecidedEvent struct {
	MatchEventMeta
	// 参加者の番号の並び。早い順
	Order []int
}

// 山札を混ぜた。並びは見せないので、何も持たない
type MatchDrawPilesShuffledEvent struct{ MatchEventMeta }

type MatchHandsDealtEvent struct {
	MatchEventMeta
	// 全員に配った枚数（山札が足りなければ、ある分だけ）
	Cards int
	// 参加者ごとに配ったカード（参加者の順・手札の順）。配った後の状態から作る（core#171 の決まり③。始まりから再生する画面が、
	// 誰の手札の中身も同じに再生できるようにする。core#202）
	Hands []MatchDealtHand
}

type MatchDealtHand struct {
	Participant int
	Cards       []MatchCard
	// 配った後の山札の枚数（始まりから再生する画面が、山札の残りをここから数え始めるため。2026-11-28 オーナー。core#213）
	DrawPileCount int
}

type MatchCardDrawnEvent struct {
	MatchEventMeta
	Participant int
	Card        MatchCard
}

// 山札が空のまま引くときに、捨て札を混ぜて山札にした。並びは見せないので、枚数だけを持つ
type MatchDiscardPileShuffledEvent struct {
	MatchEventMeta
	Participant int
	// 山札にした枚数（捨て札はこれで空になる）
	DrawPileCount int
}

// ターンを終えるときに、手札が上限を超えていた。上限まで捨ててからターンを終える
type MatchHandLimitExceededEvent struct {
	MatchEventMeta
	Participant  int
	HandCount    int
	MaxHandCards int
}

type MatchCardDiscardedEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
}

type MatchDiceRolledEvent struct {
	MatchEventMeta
	Participant int
	// 出た目の合計（進む歩数）
	Value int
	// 複数のサイコロを同時に振ったときの 1 個ずつの目（1 個のときは空）
	Dice []int
	// 振った人に続いていたスペルの効果（振り方を決めたもの。無ければ nil）。直前の状態から作る（core#173）
	SpellEffect *SpellEffect
}

// スペルを使い、対象のプレイヤーにターンをまたいで効き続ける効果がかかった
type MatchSpellEffectStartedEvent struct {
	MatchEventMeta
	Participant int
	Target      int
	Effect      MatchLastingSpellEffect
}

// 周回回復で、領地のクリーチャーの HP が回復した。位置・カード・回復した後の HP は、イベントは持たず、直前の状態から作る（core#114）
type MatchLapCreatureHitPointsRecoveredEvent struct {
	MatchEventMeta
	Participant int
	Position    BoardPosition
	Creature    int
	Card        MatchCard
	Amount      int
	// 回復した後の HP（回復する前は HitPoints - Amount）
	HitPoints int
}

// スペルで、領地のクリーチャーにダメージを与えた（RemainingHitPoints が 0 なら続けて破壊される）
type MatchSpellCreatureDamagedEvent struct {
	MatchEventMeta
	Participant        int
	Position           BoardPosition
	Creature           int
	Damage             int
	RemainingHitPoints int
}

// 戦闘で、侵略したクリーチャーが破壊された
type MatchInvadingCreatureDestroyedEvent struct {
	MatchEventMeta
	Participant int
	// 破壊されたクリーチャーのカードと、破壊された場所（戦場）
	Card     MatchCard
	Position BoardPosition
}

// 戦闘で、守るクリーチャーが破壊された
type MatchDefendingCreatureDestroyedEvent struct {
	MatchEventMeta
	Participant int
	// 破壊されたクリーチャーのカードと、破壊された場所（戦場）
	Card     MatchCard
	Position BoardPosition
	// 破壊されたクリーチャーの持ち主（今の番の人と違うことがあり、画面のログの行が持ち主の名前で書くため。直前の状態から引く。
	// 2026-11-28 オーナー。core#213）
	Owner int
}

// ボードで、領地のクリーチャーが破壊された
type MatchBoardCreatureDestroyedEvent struct {
	MatchEventMeta
	Participant int
	// 破壊されたクリーチャーのカードと、破壊された場所（その領地）
	Card     MatchCard
	Position BoardPosition
	// 破壊されたクリーチャーの持ち主（今の番の人と違うことがあり、画面のログの行が持ち主の名前で書くため。直前の状態から引く。
	// 2026-11-28 オーナー。core#213）
	Owner int
}

// 自分のターンを終えて、続いていたスペルの効果が終わった
type MatchSpellEffectEndedEvent struct {
	MatchEventMeta
	Participant int
}

// スペルの効果で魔力を得た
type MatchMagicGainedEvent struct {
	MatchEventMeta
	Participant int
	Magic       int
	Laps        int
	MagicPerLap int
}

type MatchPieceMovedEvent struct {
	MatchEventMeta
	Participant int
	To          BoardPosition
}

type MatchCheckpointPassedEvent struct {
	MatchEventMeta
	Participant int
	Checkpoint  BoardPosition
	// 足した魔力
	Magic int
}

type MatchLapCompletedEvent struct {
	MatchEventMeta
	Participant int
	// 足した魔力の合計（LapBonus + TerritoryBonus）
	Magic int
	// 足した魔力の根拠（周回のボーナス・領地の分の額 = TerritoryCount × LapBonusPerTerritory。イベントは持たず、直前の状態から作る。core#170）
	LapBonus             int
	TerritoryBonus       int
	TerritoryCount       int
	LapBonusPerTerritory int
}

type MatchTurnEndedEvent struct {
	MatchEventMeta
	Participant int
}

type MatchEndedEvent struct {
	MatchEventMeta
	Winners []int
	Ranks   []int
	Reason  MatchEndReason
}

// 通行料を払う直前に、領地のクリーチャーの通行料の倍率が発動した。Toll は盤面の通行料、MultipliedToll は払う額
type MatchTollCreatureEffectActivatedEvent struct {
	MatchEventMeta
	Position       BoardPosition
	Percent        int
	Toll           int
	MultipliedToll int
}

// 他人の領地に止まって通行料を払った（足りなくても全額。魔力は負になる）。Owner は受け取った参加者の番号
type MatchTollPaidEvent struct {
	MatchEventMeta
	Participant int
	Owner       int
	Position    BoardPosition
	Magic       int
}

// 魔力が負の間に自分の領地を手放した。Magic は受け取った魔力
type MatchTerritoryRelinquishedEvent struct {
	MatchEventMeta
	Participant int
	Position    BoardPosition
	Creature    int
	Magic       int
}

// 領地が無くなっても魔力が負のままで、拠点からやり直す。Magic は与えられた開始時の魔力
type MatchMagicDepletedEvent struct {
	MatchEventMeta
	Participant int
	Magic       int
}

// 止まった空き地に、手札のクリーチャーを配置した（そのままターンを終える）。Creature は配置したクリーチャーの ID（Match.territories と同じ番号）
type MatchCreaturePlacedEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
	Creature  int
	Position  BoardPosition
	// 払った魔力
	Cost int
	// この出来事の直前に、選んだ人が選べた手札（Match の同じ名前の選択肢を直前の状態で計算したもの。再生の画面が、誰の番でも
	// プレイヤーの番と同じく選べる・選べないを出すため。core#200）
	PlaceChoices []int
	// 同じ直前の状態で選べなかった手札と理由（Match の同じ名前の項目。ほかの人の番でも選べない理由の札を出すため。core#213）
	PlaceUnselectables []MatchUnselectableHand
}

// 止まった他人の領地を、手札のクリーチャーで侵略した。Cost は払った魔力
type MatchTerritoryInvadedEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
	Position  BoardPosition
	Cost      int
	// 領地にいて、これから戦う守る側のクリーチャーのカード
	DefendingCreatureCard MatchCard
	// この出来事の直前に、選んだ人が選べた手札（Match の同じ名前の選択肢を直前の状態で計算したもの。再生の画面が、誰の番でも
	// プレイヤーの番と同じく選べる・選べないを出すため。core#200）
	InvadeChoices []int
	// 同じ直前の状態で選べなかった手札と理由（Match の同じ名前の項目。ほかの人の番でも選べない理由の札を出すため。core#213）
	InvadeUnselectables []MatchUnselectableHand
}

// サイコロを振る前に、手札のスペルを使った。Cost は払った魔力。効果は続くイベント（引いたカード等）
type MatchSpellUsedEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
	Cost      int
	// この出来事の直前に、選んだ人が選べた手札（Match の同じ名前の選択肢を直前の状態で計算したもの。再生の画面が、誰の番でも
	// プレイヤーの番と同じく選べる・選べないを出すため。core#200）
	SpellChoices []MatchSpellChoice
	// 同じ直前の状態で選べなかった手札と理由（Match の同じ名前の項目。ほかの人の番でも選べない理由の札を出すため。core#213）
	SpellUnselectables []MatchUnselectableHand
}

// 戦闘に出すアイテムを選んだ（攻める側も守る側も同じ）。選んだ本人にだけ返し、ほかの人には MatchItemChoiceConcealedEvent を返す
type MatchItemChosenEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
	// この出来事の直前に、選んだ人が選べた手札（Match の同じ名前の選択肢を直前の状態で計算したもの。再生の画面が、誰の番でも
	// プレイヤーの番と同じく選べる・選べないを出すため。core#200）
	ItemChoices           []int
	CreatureAsItemChoices []int
}

// 戦闘に、アイテムの代わりに出す手札のクリーチャーを選んだ（援護）。選んだ本人にだけ返す
type MatchCreatureAsItemChosenEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
	// この出来事の直前に、選んだ人が選べた手札（core#200）
	ItemChoices           []int
	CreatureAsItemChoices []int
}

// ほかの人が戦闘に出すもの（アイテム・援護・出さない）を決めた。何を決めたかは、戦闘が始まった出来事まで見せない（core#185）
type MatchItemChoiceConcealedEvent struct {
	MatchEventMeta
	Participant int
}

// 戦闘が始まった直後に、選んだアイテムを出した（攻める側も守る側も同じ）。Cost は払った魔力
type MatchItemUsedEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
	Cost      int
}

// 戦闘が始まった直後に、援護に選んだクリーチャーを出した（攻める側も守る側も同じ）。Cost は払った魔力
type MatchCreatureUsedAsItemEvent struct {
	MatchEventMeta
	Participant int
	// 手札の何番目か（0 始まり）
	HandIndex int
	Card      MatchCard
	Cost      int
}

// 戦闘の選びの出来事（選んだ・援護に選んだ・出さなかった）と、選んだ参加者
func itemChooser(event match.Event) (match.ParticipantIndex, bool) {
	switch e := event.(type) {
	case *match.ItemChosenEvent:
		return e.Participant, true
	case *match.CreatureAsItemChosenEvent:
		return e.Participant, true
	case *match.ItemSkippedEvent:
		return e.Participant, true
	}
	return 0, false
}

// 戦闘にアイテムを出さなかった（攻める側も守る側も同じ）。選んだ本人にだけ返す
type MatchItemSkippedEvent struct {
	MatchEventMeta
	Participant int
	// この出来事の直前に、選んだ人が選べた手札（Match の同じ名前の選択肢を直前の状態で計算したもの。再生の画面が、誰の番でも
	// プレイヤーの番と同じく選べる・選べないを出すため。core#200）
	ItemChoices           []int
	CreatureAsItemChoices []int
}

// 戦闘のどちら側か
type MatchBattleSide string

const (
	MatchBattleSideAttacker MatchBattleSide = "attacker"
	MatchBattleSideDefender MatchBattleSide = "defender"
)

// 戦闘の中の AT・HP
type MatchBattleStats struct {
	Attack    int
	HitPoints int
}

// 戦闘が始まった。効果を当てる前の両方の AT・HP
type MatchBattleStartedEvent struct {
	MatchEventMeta
	Attacker MatchBattleStats
	Defender MatchBattleStats
	// 両方が戦闘に出したアイテム（援護で出したクリーチャーを含む）。出さなかったら nil。伏せていた選びは、戦闘が始まって初めて分かる
	// （選んだ時点は、選んだ本人にしか返さないため。core#185）
	AttackerItem *MatchCard
	DefenderItem *MatchCard
}

// 戦闘の AT・HP の増減（下限で止まった後の実際の量）と当てた後の値。当てた後の値はイベントに無く、直前の状態の戦闘の中の値に
// 増減を当てて作る（画面が計算せずに再生するため）
type MatchBattleStatChange struct {
	AttackDelta    int
	HitPointsDelta int
	Attack         int
	HitPoints      int
}

// 攻める側に支援効果が発動した。根拠（隣の領地の位置と 1 つあたりの AT の増加）は戦闘の入力から添える
type MatchBattleSupportEffectActivatedEvent struct {
	MatchEventMeta
	Side              MatchBattleSide
	Positions         []BoardPosition
	BonusPerTerritory int
	Change            MatchBattleStatChange
}

// 守る側に地形効果が発動した。根拠（土地の属性・レベルと 1 レベルあたりの HP の増加）は戦闘の入力から添える
type MatchBattleTerrainEffectActivatedEvent struct {
	MatchEventMeta
	Side          MatchBattleSide
	Element       BoardTileElement
	Level         int
	BonusPerLevel int
	Change        MatchBattleStatChange
}

// クリーチャーの効果が発動した（アイテムと同じ形。core#178）。クリーチャーのカードと、発動したカードの効果（値は下限で止まる前の値・範囲）を
// 戦闘の入力から添える。AT・HP を変える効果だけ Change を持つ。カードの効果は同じ種類の最初のもの（受けるダメージを 0 にするは相手が制約を
// 満たす最初のもの）を採る（1 枚が同じ種類を重ねる見本が無いため。重ねるカードを作るときに見直す）
type MatchBattleCreatureEffectActivatedEvent struct {
	MatchEventMeta
	Side            MatchBattleSide
	Effect          EffectKind
	Card            MatchCard
	ActivatedEffect Effect
	Change          *MatchBattleStatChange
}

// アイテムの効果が発動した。アイテムのカードと、発動したカードの効果（値は下限で止まる前の値）を戦闘の入力から添える。
// カードの効果は同じ種類の最初のもの（倍率は制約を満たす一番高いもの）を採る（1 枚が同じ種類を重ねる見本が無いため。重ねるカードを
// 作るときに見直す）。相手の地形効果を無効にするは、相手の HP が地形効果の分を除いた値になる変化を OpponentChange に持つ（core#177）
type MatchBattleItemEffectActivatedEvent struct {
	MatchEventMeta
	Side            MatchBattleSide
	Effect          EffectKind
	Card            MatchCard
	ActivatedEffect Effect
	Change          *MatchBattleStatChange
	OpponentChange  *MatchBattleStatChange
}

// 効果の種類（domain の effect.Kind と同じ名前）
type EffectKind string

const (
	EffectKindAttackModifier               EffectKind = "attack_modifier"
	EffectKindHitPointsModifier            EffectKind = "hit_points_modifier"
	EffectKindAttackOverride               EffectKind = "attack_override"
	EffectKindHitPointsOverride            EffectKind = "hit_points_override"
	EffectKindAttackMultiplier             EffectKind = "attack_multiplier"
	EffectKindNullifyOpponentTerrainEffect EffectKind = "nullify_opponent_terrain_effect"
	EffectKindStrikeFirst                  EffectKind = "strike_first"
	EffectKindStrikeLast                   EffectKind = "strike_last"
	EffectKindNullifyReceivedDamage        EffectKind = "nullify_received_damage"
	EffectKindTollMultiplier               EffectKind = "toll_multiplier"
	EffectKindForbidInvasion               EffectKind = "forbid_invasion"
	EffectKindForbidMovement               EffectKind = "forbid_movement"
	EffectKindReturnToHandOnDestruction    EffectKind = "return_to_hand_on_destruction"
	EffectKindGainMagicOnDestruction       EffectKind = "gain_magic_on_destruction"
	EffectKindUseCreatureAsItem            EffectKind = "use_creature_as_item"
)

// 破壊されたクリーチャーの「破壊されたとき」の効果が発動した。Owner は持ち主、ActivatedEffect は発動したカードの効果（core#182）
type MatchDestructionCreatureEffectActivatedEvent struct {
	MatchEventMeta
	Participant     int
	Owner           int
	Card            MatchCard
	Effect          EffectKind
	ActivatedEffect Effect
}

// 破壊されたカードが、持ち主の手札に戻った
type MatchCardReturnedToHandEvent struct {
	MatchEventMeta
	Participant int
	Owner       int
	Card        MatchCard
}

// 持ち主が魔力を受け取った（破壊されたら魔力を得るの結果）
type MatchMagicReceivedEvent struct {
	MatchEventMeta
	Participant int
	Owner       int
	Magic       int
}

// 戦闘の攻撃が 1 回当たった。Attack は攻撃した側のそのときの戦闘中の AT、Damage は受けた側が受けた量（攻撃無効なら 0）。
// RemainingHitPoints は受けた側の、効果で増えた分も含む残りの体力で、0 なら倒れた
type MatchCreatureStruckEvent struct {
	MatchEventMeta
	Striker            MatchBattleSide
	Attack             int
	Damage             int
	RemainingHitPoints int
}

// 守る側のクリーチャーを倒して土地を奪った。Creature は領地に入ったクリーチャーの新しい ID
type MatchInvasionSucceededEvent struct {
	MatchEventMeta
	Participant        int
	Position           BoardPosition
	Creature           int
	TerritoryHitPoints int
}

// 守る側のクリーチャーを倒せなかった。攻めたクリーチャーは生きていれば手札に戻り、倒れていれば捨て札になる
type MatchInvasionFailedEvent struct {
	MatchEventMeta
	Participant        int
	Position           BoardPosition
	Card               MatchCard
	ReturnedToHand     bool
	TerritoryHitPoints int
	// 移動で侵略して生き残ったときだけ。戻った元の領地の位置と体力
	ReturnedTo        *BoardPosition
	ReturnedHitPoints *int
}

// 領地コマンドを使える自分の領地のレベルを上げた
type MatchLandLeveledUpEvent struct {
	MatchEventMeta
	Participant int
	Position    BoardPosition
	Level       int
	Magic       int
}

// 領地コマンドを使える自分の領地のクリーチャーを空き地へ動かした
type MatchCreatureMovedEvent struct {
	MatchEventMeta
	Participant int
	From        BoardPosition
	To          BoardPosition
	Creature    int
}

// 領地コマンドを使える自分の領地のクリーチャーを他人の領地へ動かし、侵略した
type MatchTerritoryInvadedByMoveEvent struct {
	MatchEventMeta
	Participant int
	From        BoardPosition
	Position    BoardPosition
	// 動いたクリーチャーとそのカード
	Creature int
	Card     MatchCard
	// 領地にいて、これから戦う守る側のクリーチャーのカード
	DefendingCreatureCard MatchCard
}

// 領地コマンドを使える自分の領地の土地の属性を変えた
type MatchLandElementChangedEvent struct {
	MatchEventMeta
	Participant int
	Position    BoardPosition
	Element     BoardTileElement
	Magic       int
	// 払った魔力の根拠（Magic = BaseLandValue × Multiplier）
	BaseLandValue int
	Multiplier    int
}

// 領地のクリーチャーを手札のクリーチャーと入れ替えた
type MatchCreatureExchangedEvent struct {
	MatchEventMeta
	Participant  int
	Position     BoardPosition
	HandIndex    int
	Card         MatchCard
	Creature     int
	Cost         int
	ReturnedCard MatchCard
	// この出来事の直前に、選んだ人が選べた手札（Match の同じ名前の選択肢を直前の状態で計算したもの。再生の画面が、誰の番でも
	// プレイヤーの番と同じく選べる・選べないを出すため。core#200）
	ExchangeChoices []MatchExchangeChoice
	// 同じ直前の状態で選べなかった手札と理由（Match の同じ名前の項目。ほかの人の番でも選べない理由の札を出すため。core#213）
	ExchangeUnselectables []MatchUnselectableExchange
}

// 戦利品のパックから引いた
type MatchRewardDrawnEvent struct {
	MatchEventMeta
	Participant int
	Pack        string
	Cards       []MatchCard
}

// プレイヤー全員が戦利品を受け取った（対戦の流れの終わり）
type MatchAllRewardsReceivedEvent struct{ MatchEventMeta }

// 「この版より後のイベント」を返す差分の query。対戦は read model を作らず、イベントストアから読んで写す。
// 登録済みのプレイヤーなら、参加していない対戦も読める（MatchAccess）
type MatchEventsHandler struct {
	open       OpenMatchFunc
	loadEvents LoadMatchEventsFunc
	entityRefs domain.EntityRefResolver
	loadNames  LoadMatchNamesFunc
}

func NewMatchEventsHandler(open OpenMatchFunc, loadEvents LoadMatchEventsFunc, entityRefs domain.EntityRefResolver, loadNames LoadMatchNamesFunc) *MatchEventsHandler {
	return &MatchEventsHandler{open: open, loadEvents: loadEvents, entityRefs: entityRefs, loadNames: loadNames}
}

// after の版より後を、古い順にすべて返す（対戦の長さはラウンドの上限で決まるので、ページ分けしない）。
// 無い対戦は ErrMatchNotFound
func (q *MatchEventsHandler) ListAfter(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID, after int64) ([]MatchEvent, error) {
	id, current, viewer, err := q.open(ctx, playerID, matchID)
	if err != nil {
		return nil, err
	}
	seat := viewerSeat(current, viewer)
	loaded, err := q.loadEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	var events []match.Event
	for _, event := range loaded {
		if event.GetMeta().AggregateVersion > after {
			events = append(events, event)
		}
	}
	changes, previousStates, err := changesByRevision(loaded, after)
	if err != nil {
		return nil, err
	}
	inputs := battleInputsByRevision(loaded)
	cards, err := q.cardsOf(ctx, events, snapshotSpecs(loaded), previousStates, inputs)
	if err != nil {
		return nil, err
	}
	result := make([]MatchEvent, 0, len(events))
	for _, event := range events {
		version := event.GetMeta().AggregateVersion
		converted, err := fromMatchEvent(event, previousStates[version], cards, inputs, changes[version], seat)
		if err != nil {
			return nil, err
		}
		result = append(result, converted)
	}
	return result, nil
}

// イベントを始めから順に当てて、after より後の版ごとに変わった値と、そのイベントを当てる直前の状態を作る。after より前も当てるのは、
// 途中からでは状態が作れないため。payload に持たせないのは、計算で出せる値を保存しないため。直前の状態は、payload が持たない
// 直前の状態から引ける値（手札の番号のカード・位置の領地のクリーチャー等。core#171）を作るのに使う
func changesByRevision(loaded []match.Event, after int64) (map[int64]MatchEventChanges, map[int64]match.Match, error) {
	changes := make(map[int64]MatchEventChanges, len(loaded))
	previousStates := make(map[int64]match.Match, len(loaded))
	var state match.State = match.InitialState()
	var previous match.Match
	for _, event := range loaded {
		next, err := match.Evolve(state, event)
		if err != nil {
			return nil, nil, fmt.Errorf("query: evolve match event %d: %w", event.GetMeta().AggregateVersion, err)
		}
		current, ok := next.(match.Match)
		if !ok {
			return nil, nil, fmt.Errorf("query: unexpected match state: %T", next)
		}
		if current.Version > after {
			changed, err := changesBetween(previous, current)
			if err != nil {
				return nil, nil, err
			}
			changes[current.Version] = changed
			previousStates[current.Version] = previous
		}
		state, previous = next, current
	}
	return changes, previousStates, nil
}

func changesBetween(previous, current match.Match) (MatchEventChanges, error) {
	changes := MatchEventChanges{TotalMagics: []MatchTotalMagicChange{}, TerritoryValues: []MatchTerritoryValue{}}
	if current.Phase.AwaitsOperation() {
		phase, err := fromMatchPhase(current.Phase)
		if err != nil {
			return MatchEventChanges{}, err
		}
		changes.Phase = &phase
	}
	before := previous.TotalMagics()
	for i, total := range current.TotalMagics() {
		if i >= len(before) || before[i] != total {
			changes.TotalMagics = append(changes.TotalMagics, MatchTotalMagicChange{Participant: i, TotalMagic: total})
		}
	}
	for _, territory := range current.Territories {
		value, toll := current.TerritoryValue(territory), current.TerritoryToll(territory)
		level, chainCount := current.LandLevel(territory.Position), current.TerritoryChainCount(territory)
		var previousChainCount *int
		if old, ok := sameTerritoryBefore(previous, current, territory); ok {
			count := previous.TerritoryChainCount(old)
			previousChainCount = &count
		}
		// 連鎖の倍率は上限で止まる（既定は 5 連鎖以上で同じ）ので、価値が変わらなくても連鎖の数の増減は届ける（core#168）
		if old, ok := previous.TerritoryAt(territory.Position); ok && previous.TerritoryValue(old) == value && previous.TerritoryToll(old) == toll &&
			previous.LandLevel(territory.Position) == level && previousChainCount != nil && *previousChainCount == chainCount {
			continue
		}
		changes.TerritoryValues = append(changes.TerritoryValues, MatchTerritoryValue{
			Position: NewBoardPosition(territory.Position.X.Int(), territory.Position.Y.Int()), Value: value, Toll: toll,
			Level: level, ChainCount: chainCount, PreviousChainCount: previousChainCount,
		})
	}
	return changes, nil
}

// イベントの前にその領地に当たる領地。同じクリーチャー（移動・属性の変更）を先に探し、無ければ同じ位置で同じ持ち主の領地（交換で
// クリーチャーの ID が変わる）。どちらも無ければ、この持ち主の連鎖に新しく入った（配置した・奪った）
func sameTerritoryBefore(previous, current match.Match, territory match.Territory) (match.Territory, bool) {
	for _, old := range previous.Territories {
		if old.Creature == territory.Creature {
			return old, true
		}
	}
	old, ok := previous.TerritoryAt(territory.Position)
	if !ok {
		return match.Territory{}, false
	}
	oldOwner, oldOK := previous.TerritoryOwner(old)
	owner, currentOK := current.TerritoryOwner(territory)
	if !oldOK || !currentOK || oldOwner != owner {
		return match.Territory{}, false
	}
	return old, true
}

// 戦闘の出来事の版ごとの、その戦闘の入力（直前の BattleStartedEvent）。after によらず読んだイベントのすべてから探す。
// 効果の根拠は入力にだけあり、出来事は種類しか持たないため（core#171）
func battleInputsByRevision(loaded []match.Event) map[int64]match.BattleInput {
	inputs := map[int64]match.BattleInput{}
	var current match.BattleInput
	for _, event := range loaded {
		switch e := event.(type) {
		case *match.BattleStartedEvent:
			current = e.Input
		case *match.BattleSupportEffectActivatedEvent, *match.BattleTerrainEffectActivatedEvent, *match.BattleCreatureEffectActivatedEvent, *match.BattleItemEffectActivatedEvent:
			inputs[event.GetMeta().AggregateVersion] = current
		}
	}
	return inputs
}

// 対戦を作ったときに写した性能（最初のイベント。after によらず、読んだイベントのすべてから探す）
func snapshotSpecs(loaded []match.Event) map[card.Ref]match.CardSpec {
	specs := map[card.Ref]match.CardSpec{}
	for _, event := range loaded {
		if created, ok := event.(*match.CreatedEvent); ok {
			for _, participant := range created.Participants {
				for _, entry := range participant.Cards {
					specs[entry.Card] = entry.Spec
				}
			}
		}
	}
	return specs
}

// イベントが述べたカードの名前と種類を、1 回でまとめて引く。対戦の中のカードの性能は写し、戦利品は写した cards の性能
func (q *MatchEventsHandler) cardsOf(ctx context.Context, events []match.Event, specs map[card.Ref]match.CardSpec, previousStates map[int64]match.Match, battleInputs map[int64]match.BattleInput) (map[domain.EntityRef]MatchCard, error) {
	var refs []domain.EntityRef
	inDeck := map[domain.EntityRef]match.CardSpec{}
	for _, event := range events {
		version := event.GetMeta().AggregateVersion
		if e, ok := event.(*match.RewardDrawnEvent); ok {
			for _, reward := range e.Cards {
				refs = append(refs, domain.NewEntityRef(reward.EntityType, reward.ID))
			}
			continue
		}
		for _, used := range cardsOfEvent(event, previousStates[version], battleInputs[version]) {
			ref := domain.NewEntityRef(used.EntityType, used.ID)
			refs = append(refs, ref)
			inDeck[ref] = specs[used]
		}
	}
	if len(refs) == 0 {
		return nil, nil
	}
	publicIDs, err := q.entityRefs.PublicIDs(ctx, refs)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(publicIDs))
	for _, publicID := range publicIDs {
		ids = append(ids, publicID)
	}
	names, err := q.loadNames(ctx, nil, nil, ids)
	if err != nil {
		return nil, err
	}
	cards := make(map[domain.EntityRef]MatchCard, len(refs))
	for _, ref := range refs {
		publicID, ok := publicIDs[ref]
		if !ok {
			return nil, fmt.Errorf("query: card %v of match event has no public id", ref)
		}
		found, ok := names.Cards[publicID]
		if !ok {
			return nil, fmt.Errorf("query: card %s of match event is not found", publicID)
		}
		if spec, ok := inDeck[ref]; ok {
			found = withSpec(found, spec)
		}
		cards[ref] = found
	}
	return cards, nil
}

// 戦闘に出したアイテム（援護で出したクリーチャーを含む）のカード。出さなかったら無い
func battleItemRef(combatant match.BattleCombatant) (card.Ref, bool) {
	switch {
	case combatant.Item != nil:
		return combatant.Item.Card, true
	case combatant.CreatureAsItem != nil:
		return combatant.CreatureAsItem.Card, true
	}
	return card.Ref{}, false
}

func battleItemCard(combatant match.BattleCombatant, cards map[domain.EntityRef]MatchCard) *MatchCard {
	ref, ok := battleItemRef(combatant)
	if !ok {
		return nil
	}
	found := cardOf(ref, cards)
	return &found
}

// イベントが述べる、対戦の中のカード（名前を 1 回でまとめて引くため）。fromMatchEvent が同じ関数で引く
func cardsOfEvent(event match.Event, previous match.Match, input match.BattleInput) []card.Ref {
	switch e := event.(type) {
	case *match.BattleStartedEvent:
		var refs []card.Ref
		for _, combatant := range []match.BattleCombatant{e.Input.Attacker, e.Input.Defender} {
			if ref, ok := battleItemRef(combatant); ok {
				refs = append(refs, ref)
			}
		}
		return refs
	case *match.HandsDealtEvent:
		var refs []card.Ref
		for _, dealt := range dealtParticipants(previous, e) {
			refs = append(refs, dealt.Hand...)
		}
		return refs
	case *match.CardDrawnEvent:
		return []card.Ref{topOfDrawPile(previous, e.Participant)}
	case *match.CardDiscardedEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex)}
	case *match.CreaturePlacedEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex)}
	case *match.CreatureExchangedEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex), creatureAt(previous, e.Position).Card}
	case *match.TerritoryInvadedEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex), creatureAt(previous, positionOf(previous, e.Participant)).Card}
	case *match.TerritoryInvadedByMoveEvent:
		return []card.Ref{creatureAt(previous, e.From).Card, creatureAt(previous, e.Position).Card}
	case *match.ItemUsedEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex)}
	case *match.CreatureUsedAsItemEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex)}
	case *match.ItemChosenEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex)}
	case *match.CreatureAsItemChosenEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex)}
	case *match.SpellUsedEvent:
		return []card.Ref{handCard(previous, e.Participant, e.HandIndex)}
	case *match.InvasionFailedEvent:
		if previous.Invasion != nil {
			return []card.Ref{previous.Invasion.Card}
		}
	case *match.InvadingCreatureDestroyedEvent:
		if previous.Invasion != nil {
			return []card.Ref{previous.Invasion.Card}
		}
	case *match.DestructionCreatureEffectActivatedEvent:
		return []card.Ref{e.Card}
	case *match.CardReturnedToHandEvent:
		return []card.Ref{e.Card}
	case *match.DefendingCreatureDestroyedEvent:
		if previous.Invasion != nil {
			return []card.Ref{creatureAt(previous, previous.Invasion.Position).Card}
		}
	case *match.BoardCreatureDestroyedEvent:
		if position, ok := destroyedOnBoard(previous); ok {
			return []card.Ref{creatureAt(previous, position).Card}
		}
	case *match.LapCreatureHitPointsRecoveredEvent:
		if placed, ok := previous.PlacedCreature(e.Creature); ok {
			return []card.Ref{placed.Card}
		}
	case *match.BattleItemEffectActivatedEvent:
		// 戦闘の開始が after より前でも引けるように、出来事の版から入力を引く
		if used := battleCombatant(input, e.Side).Item; used != nil {
			return []card.Ref{used.Card}
		}
	case *match.BattleCreatureEffectActivatedEvent:
		return []card.Ref{battleCombatant(input, e.Side).Card}
	}
	return nil
}

// 直前の状態から引く値（payload に持たない。core#171）。引けない形のイベントは Evolve が断るので、ここでは零の値で返す
// 配った後の参加者ごとの状態（参加者の順）。配るイベントは枚数しか持たないので、直前の状態に当てて引く
func dealtParticipants(previous match.Match, e *match.HandsDealtEvent) []match.ParticipantState {
	next, err := match.Evolve(previous, e)
	if err != nil {
		return nil
	}
	dealt, ok := next.(match.Match)
	if !ok {
		return nil
	}
	return dealt.Participants
}

func handCard(previous match.Match, participant match.ParticipantIndex, handIndex int) card.Ref {
	if int(participant) >= len(previous.Participants) {
		return card.Ref{}
	}
	hand := previous.Participants[participant].Hand
	if handIndex < 0 || handIndex >= len(hand) {
		return card.Ref{}
	}
	return hand[handIndex]
}

func topOfDrawPile(previous match.Match, participant match.ParticipantIndex) card.Ref {
	if int(participant) >= len(previous.Participants) || len(previous.Participants[participant].DrawPile) == 0 {
		return card.Ref{}
	}
	return previous.Participants[participant].DrawPile[0]
}

func positionOf(previous match.Match, participant match.ParticipantIndex) board.Position {
	if int(participant) >= len(previous.Participants) {
		return board.Position{}
	}
	return previous.Participants[participant].Position
}

func creatureAt(previous match.Match, position board.Position) match.PlacedCreature {
	territory, ok := previous.TerritoryAt(position)
	if !ok {
		return match.PlacedCreature{}
	}
	placed, _ := previous.PlacedCreature(territory.Creature)
	return placed
}

// 今の番の人がいるマス
func currentPosition(previous match.Match) board.Position {
	index, ok := previous.CurrentParticipant()
	if !ok {
		return board.Position{}
	}
	return positionOf(previous, index)
}

// 振った人に続いていたスペルの効果（振るときに効く）
func rollingSpellEffect(previous match.Match, participant match.ParticipantIndex) *SpellEffect {
	if int(participant) >= len(previous.Participants) || previous.Participants[participant].LastingSpellEffect == nil {
		return nil
	}
	effect := fromSpellEffect(previous.Participants[participant].LastingSpellEffect.Effect)
	return &effect
}

// 魔力を得たスペルの根拠（周回を終えた回数と 1 周あたり）。使ったスペルは直前に捨て札の最後に入っている
func magicGainedBasis(previous match.Match, participant match.ParticipantIndex) (int, int) {
	if int(participant) >= len(previous.Participants) {
		return 0, 0
	}
	state := previous.Participants[participant]
	if len(state.DiscardPile) == 0 {
		return state.Laps, 0
	}
	spec := previous.CardSpecs()[state.DiscardPile[len(state.DiscardPile)-1]]
	if spec.Spell == nil || spec.Spell.Effect.GainMagic == nil {
		return state.Laps, 0
	}
	return state.Laps, spec.Spell.Effect.GainMagic.PerLap.Int()
}

// 属性の変更に掛けた倍率（変える前の属性で決まる）。直前の状態の選択肢から引く
func landElementChangeMultiplier(previous match.Match, position board.Position, element element.Land) int {
	for _, choice := range previous.ElementChangeChoices() {
		if choice.Position == position && choice.Element == element {
			return choice.Multiplier
		}
	}
	return 0
}

func boardPosition(position board.Position) BoardPosition {
	return NewBoardPosition(position.X.Int(), position.Y.Int())
}

func cardOf(ref card.Ref, cards map[domain.EntityRef]MatchCard) MatchCard {
	return cards[domain.NewEntityRef(ref.EntityType, ref.ID)]
}

// 見ているプレイヤーが参加者の何番目か。参加せずに見ている部屋の持ち主は、どの参加者でもない -1
func viewerSeat(current match.Match, viewer player.ID) int {
	for index, participant := range current.Participants {
		if participant.Participant.Player != nil && participant.Participant.Player.Player == viewer {
			return index
		}
	}
	return -1
}

// seat は見ているプレイヤーの席（参加していなければ -1）。戦闘のアイテムの選び（選んだ・援護に選んだ・出さなかった）は、選んだ本人に
// だけ中身を返し、ほかの人には「手札を決めた」だけを返す（戦闘が始まるまで、出したか・何を出したかを見せないため。core#185）
func fromMatchEvent(event match.Event, previous match.Match, cards map[domain.EntityRef]MatchCard, battleInputs map[int64]match.BattleInput, changes MatchEventChanges, seat int) (MatchEvent, error) {
	meta := MatchEventMeta{Revision: event.GetMeta().AggregateVersion, OccurredAt: event.GetMeta().OccurredAt, Changes: changes}
	if chooser, ok := itemChooser(event); ok && chooser.Int() != seat {
		return MatchItemChoiceConcealedEvent{meta, chooser.Int()}, nil
	}
	switch e := event.(type) {
	case *match.CreatedEvent:
		return MatchCreatedEvent{meta}, nil
	case *match.TurnOrderDecidedEvent:
		return MatchTurnOrderDecidedEvent{meta, participantNumbers(e.Order)}, nil
	case *match.DrawPilesShuffledEvent:
		return MatchDrawPilesShuffledEvent{meta}, nil
	case *match.HandsDealtEvent:
		hands := []MatchDealtHand{}
		for participant, dealt := range dealtParticipants(previous, e) {
			converted := make([]MatchCard, len(dealt.Hand))
			for i, ref := range dealt.Hand {
				converted[i] = cardOf(ref, cards)
			}
			hands = append(hands, MatchDealtHand{Participant: participant, Cards: converted, DrawPileCount: len(dealt.DrawPile)})
		}
		return MatchHandsDealtEvent{meta, e.Cards, hands}, nil
	case *match.CardDrawnEvent:
		return MatchCardDrawnEvent{meta, e.Participant.Int(), cardOf(topOfDrawPile(previous, e.Participant), cards)}, nil
	case *match.DiscardPileShuffledEvent:
		return MatchDiscardPileShuffledEvent{meta, e.Participant.Int(), len(e.DrawPile)}, nil
	case *match.DestructionCreatureEffectActivatedEvent:
		kind, err := fromEffectKind(e.Effect)
		if err != nil {
			return nil, err
		}
		var activated Effect
		if spec := previous.CardSpecs()[e.Card].Creature; spec != nil {
			if index := slices.IndexFunc(spec.Effects, func(value effect.Effect) bool { return value.Kind() == e.Effect }); index >= 0 {
				activated = queryEffect(spec.Effects[index])
			}
		}
		return MatchDestructionCreatureEffectActivatedEvent{meta, e.Participant.Int(), e.Owner.Int(), cardOf(e.Card, cards), kind, activated}, nil
	case *match.CardReturnedToHandEvent:
		return MatchCardReturnedToHandEvent{meta, e.Participant.Int(), e.Owner.Int(), cardOf(e.Card, cards)}, nil
	case *match.MagicReceivedEvent:
		return MatchMagicReceivedEvent{meta, e.Participant.Int(), e.Owner.Int(), e.Magic}, nil
	case *match.HandLimitExceededEvent:
		handCount := 0
		if int(e.Participant) < len(previous.Participants) {
			handCount = len(previous.Participants[e.Participant].Hand)
		}
		return MatchHandLimitExceededEvent{meta, e.Participant.Int(), handCount, previous.Rules.MaxHandCards.Int()}, nil
	case *match.CardDiscardedEvent:
		return MatchCardDiscardedEvent{meta, e.Participant.Int(), e.HandIndex, cardOf(handCard(previous, e.Participant, e.HandIndex), cards)}, nil
	case *match.DiceRolledEvent:
		dice := e.Dice
		if dice == nil {
			dice = []int{}
		}
		return MatchDiceRolledEvent{meta, e.Participant.Int(), e.Value, dice, rollingSpellEffect(previous, e.Participant)}, nil
	case *match.SpellEffectStartedEvent:
		lasting := e.Effect
		return MatchSpellEffectStartedEvent{meta, e.Participant.Int(), e.Target.Int(), *fromLastingSpellEffect(&lasting)}, nil
	case *match.SpellEffectEndedEvent:
		return MatchSpellEffectEndedEvent{meta, e.Participant.Int()}, nil
	case *match.LapCreatureHitPointsRecoveredEvent:
		placed, ok := previous.PlacedCreature(e.Creature)
		if !ok {
			return nil, fmt.Errorf("query: lap creature hit points recovered event %d without the creature", e.AggregateVersion)
		}
		var position board.Position
		for _, territory := range previous.Territories {
			if territory.Creature == e.Creature {
				position = territory.Position
			}
		}
		return MatchLapCreatureHitPointsRecoveredEvent{
			meta, e.Participant.Int(), boardPosition(position), e.Creature.Int(), cardOf(placed.Card, cards), e.Amount, placed.HitPoints.Int() + e.Amount,
		}, nil
	case *match.SpellCreatureDamagedEvent:
		return MatchSpellCreatureDamagedEvent{meta, e.Participant.Int(), boardPosition(e.Position), creatureAt(previous, e.Position).ID.Int(), e.Damage, e.RemainingHitPoints.Int()}, nil
	case *match.InvadingCreatureDestroyedEvent:
		if previous.Invasion == nil {
			return nil, fmt.Errorf("query: invading creature destroyed event %d without invasion", e.AggregateVersion)
		}
		return MatchInvadingCreatureDestroyedEvent{meta, e.Participant.Int(), cardOf(previous.Invasion.Card, cards), boardPosition(previous.Invasion.Position)}, nil
	case *match.DefendingCreatureDestroyedEvent:
		if previous.Invasion == nil {
			return nil, fmt.Errorf("query: defending creature destroyed event %d without invasion", e.AggregateVersion)
		}
		position := previous.Invasion.Position
		destroyed := creatureAt(previous, position)
		return MatchDefendingCreatureDestroyedEvent{meta, e.Participant.Int(), cardOf(destroyed.Card, cards), boardPosition(position), destroyed.Owner.Int()}, nil
	case *match.BoardCreatureDestroyedEvent:
		position, ok := destroyedOnBoard(previous)
		if !ok {
			return nil, fmt.Errorf("query: board creature destroyed event %d without the destroyed creature", e.AggregateVersion)
		}
		destroyed := creatureAt(previous, position)
		return MatchBoardCreatureDestroyedEvent{meta, e.Participant.Int(), cardOf(destroyed.Card, cards), boardPosition(position), destroyed.Owner.Int()}, nil
	case *match.MagicGainedEvent:
		laps, perLap := magicGainedBasis(previous, e.Participant)
		return MatchMagicGainedEvent{meta, e.Participant.Int(), e.Magic, laps, perLap}, nil
	case *match.PieceMovedEvent:
		return MatchPieceMovedEvent{meta, e.Participant.Int(), boardPosition(e.To)}, nil
	case *match.CheckpointPassedEvent:
		return MatchCheckpointPassedEvent{meta, e.Participant.Int(), boardPosition(positionOf(previous, e.Participant)), e.Magic}, nil
	case *match.LapCompletedEvent:
		territoryCount := previous.TerritoryCount(e.Participant)
		return MatchLapCompletedEvent{
			meta, e.Participant.Int(), e.Magic, previous.Rules.LapBonus,
			territoryCount * previous.Rules.LapBonusPerTerritory, territoryCount, previous.Rules.LapBonusPerTerritory,
		}, nil
	case *match.TurnEndedEvent:
		return MatchTurnEndedEvent{meta, e.Participant.Int()}, nil
	case *match.MatchEndedEvent:
		outcome, err := fromMatchResult(match.Result{Winners: e.Winners, Ranks: e.Ranks, Reason: e.Reason})
		if err != nil {
			return nil, err
		}
		return MatchEndedEvent{meta, outcome.Winners, outcome.Ranks, outcome.Reason}, nil
	case *match.RewardDrawnEvent:
		drawn := make([]MatchCard, len(e.Cards))
		for i, reward := range e.Cards {
			drawn[i] = cardOf(reward, cards)
		}
		return MatchRewardDrawnEvent{meta, e.Participant.Int(), string(e.Pack), drawn}, nil
	case *match.AllRewardsReceivedEvent:
		return MatchAllRewardsReceivedEvent{meta}, nil
	case *match.TollCreatureEffectActivatedEvent:
		// 今の番の人が止まっている領地。倍率は盤面の通行料に掛けて切り捨てる（Decide の payToll と同じ。払った額は続く TollPaidEvent）
		position := currentPosition(previous)
		territory, _ := previous.TerritoryAt(position)
		percent, _ := creatureAt(previous, position).Base.TollMultiplier()
		toll := previous.TerritoryToll(territory)
		return MatchTollCreatureEffectActivatedEvent{meta, boardPosition(position), percent.Int(), toll, toll * percent.Int() / 100}, nil
	case *match.TollPaidEvent:
		position := positionOf(previous, e.Participant)
		territory, _ := previous.TerritoryAt(position)
		owner, _ := previous.TerritoryOwner(territory)
		return MatchTollPaidEvent{meta, e.Participant.Int(), owner.Int(), boardPosition(position), e.Magic}, nil
	case *match.TerritoryRelinquishedEvent:
		return MatchTerritoryRelinquishedEvent{meta, e.Participant.Int(), boardPosition(e.Position), creatureAt(previous, e.Position).ID.Int(), e.Magic}, nil
	case *match.MagicDepletedEvent:
		return MatchMagicDepletedEvent{meta, e.Participant.Int(), e.Magic}, nil
	case *match.CreaturePlacedEvent:
		var unselectables Match
		if err := withUnselectables(&unselectables, previous); err != nil {
			return nil, err
		}
		placed := cardOf(handCard(previous, e.Participant, e.HandIndex), cards)
		return MatchCreaturePlacedEvent{meta, e.Participant.Int(), e.HandIndex, placed, e.Creature.Int(), boardPosition(positionOf(previous, e.Participant)), e.Cost.Int(), intChoices(previous.PlaceChoices()), unselectables.PlaceUnselectables}, nil
	case *match.TerritoryInvadedEvent:
		var unselectables Match
		if err := withUnselectables(&unselectables, previous); err != nil {
			return nil, err
		}
		position := positionOf(previous, e.Participant)
		invading := cardOf(handCard(previous, e.Participant, e.HandIndex), cards)
		return MatchTerritoryInvadedEvent{meta, e.Participant.Int(), e.HandIndex, invading, boardPosition(position), e.Cost.Int(), cardOf(creatureAt(previous, position).Card, cards), intChoices(previous.InvadeChoices()), unselectables.InvadeUnselectables}, nil
	case *match.SpellUsedEvent:
		var unselectables Match
		if err := withUnselectables(&unselectables, previous); err != nil {
			return nil, err
		}
		return MatchSpellUsedEvent{meta, e.Participant.Int(), e.HandIndex, cardOf(handCard(previous, e.Participant, e.HandIndex), cards), e.Cost.Int(), spellChoicesOf(previous), unselectables.SpellUnselectables}, nil
	case *match.ItemChosenEvent:
		return MatchItemChosenEvent{meta, e.Participant.Int(), e.HandIndex, cardOf(handCard(previous, e.Participant, e.HandIndex), cards), intChoices(previous.ItemChoices()), intChoices(previous.CreatureAsItemChoices())}, nil
	case *match.CreatureAsItemChosenEvent:
		return MatchCreatureAsItemChosenEvent{meta, e.Participant.Int(), e.HandIndex, cardOf(handCard(previous, e.Participant, e.HandIndex), cards), intChoices(previous.ItemChoices()), intChoices(previous.CreatureAsItemChoices())}, nil
	case *match.ItemUsedEvent:
		return MatchItemUsedEvent{meta, e.Participant.Int(), e.HandIndex, cardOf(handCard(previous, e.Participant, e.HandIndex), cards), e.Cost.Int()}, nil
	case *match.CreatureUsedAsItemEvent:
		return MatchCreatureUsedAsItemEvent{meta, e.Participant.Int(), e.HandIndex, cardOf(handCard(previous, e.Participant, e.HandIndex), cards), e.Cost.Int()}, nil
	case *match.ItemSkippedEvent:
		return MatchItemSkippedEvent{meta, e.Participant.Int(), intChoices(previous.ItemChoices()), intChoices(previous.CreatureAsItemChoices())}, nil
	case *match.LandLeveledUpEvent:
		return MatchLandLeveledUpEvent{meta, e.Participant.Int(), boardPosition(e.Position), e.Level, e.Magic}, nil
	case *match.CreatureMovedEvent:
		return MatchCreatureMovedEvent{meta, e.Participant.Int(), boardPosition(e.From), boardPosition(e.To), creatureAt(previous, e.From).ID.Int()}, nil
	case *match.TerritoryInvadedByMoveEvent:
		mover := creatureAt(previous, e.From)
		return MatchTerritoryInvadedByMoveEvent{meta, e.Participant.Int(), boardPosition(e.From), boardPosition(e.Position), mover.ID.Int(), cardOf(mover.Card, cards), cardOf(creatureAt(previous, e.Position).Card, cards)}, nil
	case *match.LandElementChangedEvent:
		element, err := NewBoardTileElement(e.Element.String())
		if err != nil {
			return nil, err
		}
		return MatchLandElementChangedEvent{meta, e.Participant.Int(), boardPosition(e.Position), element, e.Magic, previous.Rules.BaseLandValue, landElementChangeMultiplier(previous, e.Position, e.Element)}, nil
	case *match.CreatureExchangedEvent:
		var unselectables Match
		if err := withUnselectables(&unselectables, previous); err != nil {
			return nil, err
		}
		exchanged := cardOf(handCard(previous, e.Participant, e.HandIndex), cards)
		returned := cardOf(creatureAt(previous, e.Position).Card, cards)
		return MatchCreatureExchangedEvent{meta, e.Participant.Int(), boardPosition(e.Position), e.HandIndex, exchanged, e.Creature.Int(), e.Cost.Int(), returned, exchangeChoicesOf(previous), unselectables.ExchangeUnselectables}, nil
	case *match.BattleStartedEvent:
		attacker, defender := e.Input.Attacker, e.Input.Defender
		return MatchBattleStartedEvent{
			meta,
			MatchBattleStats{attacker.Attack.Int(), attacker.HitPoints.Int()},
			MatchBattleStats{defender.Attack.Int(), defender.HitPoints.Int()},
			battleItemCard(attacker, cards),
			battleItemCard(defender, cards),
		}, nil
	case *match.BattleSupportEffectActivatedEvent:
		input, ok := battleInputs[e.AggregateVersion]
		if !ok || previous.Battle == nil {
			return nil, fmt.Errorf("query: support effect event %d without battle", e.AggregateVersion)
		}
		side, err := fromBattleSide(e.Side)
		if err != nil {
			return nil, err
		}
		adjacent := input.Combatant(e.Side).AdjacentTerritories
		positions := make([]BoardPosition, len(adjacent))
		for i, position := range adjacent {
			positions[i] = boardPosition(position)
		}
		change := statChange(previous.Battle.Creature(e.Side), match.BattleStatChange{AttackDelta: e.AttackDelta})
		return MatchBattleSupportEffectActivatedEvent{meta, side, positions, input.Rules.AdjacentTerritoryBonus.Int(), change}, nil
	case *match.BattleTerrainEffectActivatedEvent:
		input, ok := battleInputs[e.AggregateVersion]
		if !ok || previous.Battle == nil {
			return nil, fmt.Errorf("query: terrain effect event %d without battle", e.AggregateVersion)
		}
		element, err := NewBoardTileElement(input.Land.Element.String())
		if err != nil {
			return nil, err
		}
		change := statChange(previous.Battle.Defender, match.BattleStatChange{HitPointsDelta: e.HitPointsDelta})
		return MatchBattleTerrainEffectActivatedEvent{meta, MatchBattleSideDefender, element, input.Land.Level, input.Rules.TerrainBonusPerLevel.Int(), change}, nil
	case *match.BattleCreatureEffectActivatedEvent:
		input, ok := battleInputs[e.AggregateVersion]
		if !ok || previous.Battle == nil {
			return nil, fmt.Errorf("query: creature effect event %d without battle", e.AggregateVersion)
		}
		side, err := fromBattleSide(e.Side)
		if err != nil {
			return nil, err
		}
		kind, err := fromEffectKind(e.Effect)
		if err != nil {
			return nil, err
		}
		owner := battleCombatant(input, e.Side)
		activated, found := activatedEffect(owner.Spec.Effects, e.Effect, battleCombatant(input, opponentSide(e.Side)).Spec.Elements)
		if !found {
			return nil, fmt.Errorf("query: creature effect event %d without the effect %q on the creature", e.AggregateVersion, e.Effect)
		}
		converted := MatchBattleCreatureEffectActivatedEvent{MatchEventMeta: meta, Side: side, Effect: kind, Card: cardOf(owner.Card, cards), ActivatedEffect: queryEffect(activated)}
		if e.Change != nil {
			change := statChange(previous.Battle.Creature(e.Side), *e.Change)
			converted.Change = &change
		}
		return converted, nil
	case *match.BattleItemEffectActivatedEvent:
		input, ok := battleInputs[e.AggregateVersion]
		if !ok || previous.Battle == nil {
			return nil, fmt.Errorf("query: item effect event %d without battle", e.AggregateVersion)
		}
		side, err := fromBattleSide(e.Side)
		if err != nil {
			return nil, err
		}
		used := battleCombatant(input, e.Side).Item
		if used == nil {
			return nil, fmt.Errorf("query: item effect event %d without item on %s", e.AggregateVersion, e.Side)
		}
		kind, err := fromEffectKind(e.Effect)
		if err != nil {
			return nil, err
		}
		activated, found := activatedEffect(used.Spec.Effects, e.Effect, battleCombatant(input, opponentSide(e.Side)).Spec.Elements)
		if !found {
			return nil, fmt.Errorf("query: item effect event %d without the effect %q on the item", e.AggregateVersion, e.Effect)
		}
		converted := MatchBattleItemEffectActivatedEvent{MatchEventMeta: meta, Side: side, Effect: kind, Card: cardOf(used.Card, cards), ActivatedEffect: queryEffect(activated)}
		if e.Effect == effect.KindNullifyOpponentTerrainEffect {
			before := previous.Battle.Creature(opponentSide(e.Side))
			nullified := before
			nullified.TerrainEffectNullified = true
			change := statChange(before, match.BattleStatChange{HitPointsDelta: nullified.Stats().HitPoints.Int() - before.Stats().HitPoints.Int()})
			converted.OpponentChange = &change
		}
		if e.Change != nil {
			change := statChange(previous.Battle.Creature(e.Side), *e.Change)
			converted.Change = &change
		}
		return converted, nil
	case *match.CreatureStruckEvent:
		striker, err := fromBattleSide(e.Striker)
		if err != nil {
			return nil, err
		}
		// 攻撃の値はイベントに持たせず、直前の状態の戦闘中の AT から作る（Evolve が使わず、直前の状態から引けるため。core#174）
		if previous.Battle == nil {
			return nil, fmt.Errorf("query: creature struck event %d without battle", e.AggregateVersion)
		}
		attack := previous.Battle.Attacker.Stats().Attack
		if e.Striker == match.BattleSideDefender {
			attack = previous.Battle.Defender.Stats().Attack
		}
		return MatchCreatureStruckEvent{meta, striker, attack.Int(), e.Damage.Int(), e.RemainingHitPoints.Int()}, nil
	case *match.InvasionSucceededEvent:
		if previous.Invasion == nil {
			return nil, fmt.Errorf("query: conquered event %d without invasion", e.AggregateVersion)
		}
		return MatchInvasionSucceededEvent{meta, e.Participant.Int(), boardPosition(previous.Invasion.Position), e.Creature.Int(), e.TerritoryHitPoints.Int()}, nil
	case *match.InvasionFailedEvent:
		invasion, battle := previous.Invasion, previous.Battle
		if invasion == nil || battle == nil {
			return nil, fmt.Errorf("query: repelled event %d without battle", e.AggregateVersion)
		}
		// 生き残れば、手札から侵略したときは手札に、移動で侵略したときは元の領地に戻る（Evolve と同じ決まり）
		survived := battle.Attacker.Stats().HitPoints.Int() > 0
		var returnedTo *BoardPosition
		var returnedHitPoints *int
		if survived && invasion.From != nil && e.ReturnedHitPoints != nil {
			to, hitPoints := boardPosition(*invasion.From), e.ReturnedHitPoints.Int()
			returnedTo, returnedHitPoints = &to, &hitPoints
		}
		return MatchInvasionFailedEvent{meta, e.Participant.Int(), boardPosition(invasion.Position), cardOf(invasion.Card, cards), survived && invasion.From == nil, e.TerritoryHitPoints.Int(), returnedTo, returnedHitPoints}, nil
	default:
		return nil, fmt.Errorf("query: unexpected match event: %T", event)
	}
}

func battleCombatant(input match.BattleInput, side match.BattleSide) match.BattleCombatant {
	if side == match.BattleSideDefender {
		return input.Defender
	}
	return input.Attacker
}

// 直前の戦闘の中の値に増減を当てた後の値を添える（下限は増減が既に止まった後の量なので、足すだけで合う）
func statChange(before match.BattleCreature, change match.BattleStatChange) MatchBattleStatChange {
	stats := before.Stats()
	return MatchBattleStatChange{
		AttackDelta: change.AttackDelta, HitPointsDelta: change.HitPointsDelta,
		Attack: stats.Attack.Int() + change.AttackDelta, HitPoints: stats.HitPoints.Int() + change.HitPointsDelta,
	}
}

// 発動したカードの効果。同じ種類の最初のもの（倍率は相手のクリーチャーの属性で制約を満たす一番高いもの、受けるダメージを 0 にするは
// 制約を満たす最初のもの）
func activatedEffect(effects effect.Effects, kind effect.Kind, opponentElements []element.Creature) (effect.Effect, bool) {
	var activated effect.Effect
	found := false
	for _, candidate := range effects {
		switch {
		case candidate.Kind() != kind:
			continue
		case candidate.AttackMultiplier != nil:
			if candidate.AttackMultiplier.Constraints.SatisfiedByOpponentCreatureElements(opponentElements) && (!found || candidate.AttackMultiplier.Percent > activated.AttackMultiplier.Percent) {
				activated, found = candidate, true
			}
		case candidate.NullifyReceivedDamage != nil:
			if candidate.NullifyReceivedDamage.Constraints.SatisfiedByOpponentCreatureElements(opponentElements) {
				return candidate, true
			}
		default:
			return candidate, true
		}
	}
	return activated, found
}

func fromEffectKind(kind effect.Kind) (EffectKind, error) {
	if _, err := effect.NewKind(kind.String()); err != nil {
		return "", fmt.Errorf("query: unknown effect kind: %q", kind)
	}
	return EffectKind(kind), nil
}

func opponentSide(side match.BattleSide) match.BattleSide {
	if side == match.BattleSideAttacker {
		return match.BattleSideDefender
	}
	return match.BattleSideAttacker
}

func fromBattleSide(side match.BattleSide) (MatchBattleSide, error) {
	switch side {
	case match.BattleSideAttacker:
		return MatchBattleSideAttacker, nil
	case match.BattleSideDefender:
		return MatchBattleSideDefender, nil
	default:
		return "", fmt.Errorf("query: unknown battle side: %q", side)
	}
}

func participantNumbers(indexes []match.ParticipantIndex) []int {
	numbers := make([]int, len(indexes))
	for i, index := range indexes {
		numbers[i] = index.Int()
	}
	return numbers
}

// ボードで破壊される領地（HP が 0 になった領地のクリーチャー。Evolve と同じ決まり）
func destroyedOnBoard(previous match.Match) (board.Position, bool) {
	for _, territory := range previous.Territories {
		if placed, ok := previous.PlacedCreature(territory.Creature); ok && placed.HitPoints.Int() == 0 {
			return territory.Position, true
		}
	}
	return board.Position{}, false
}
