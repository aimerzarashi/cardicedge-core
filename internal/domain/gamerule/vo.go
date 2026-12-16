package gamerule

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/player"
)

type ID int64

var entityType = domain.NewEntityType("GameRule")

func (ID) EntityType() domain.EntityType {
	return entityType
}

func (id ID) Int64() int64 {
	return int64(id)
}

func NewID(value int64) (ID, error) {
	if value <= 0 {
		return 0, errors.New("game rule id must be positive")
	}
	return ID(value), nil
}

const MaxNameLength = 20

type Name string

// 長さは正規化する前の値で数える（画面で見える文字数で決まりを伝えるため）
func NewName(value string) (Name, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", ErrNameEmpty
	}
	if utf8.RuneCountInString(trimmed) > MaxNameLength {
		return "", ErrNameTooLong
	}
	return Name(trimmed), nil
}

func (n Name) String() string {
	return string(n)
}

// ゲーム全体のルールの値は、何の決まりかでカテゴリに分け、カテゴリごとの spec にする。spec は変える操作が互いに衝突しない単位で、
// タグもカテゴリごとに持つ（2026-12-12 オーナー。core#223）。どのサービスで使うかでは分けない。
// カード名・デッキ名の長さは値の形の決まりなので、ここには入れない（それぞれの値オブジェクトの検証として残す）

// プレイヤーの spec。値の型は意味の持ち主の側に置き、ここは組み合わせて持つだけ（項目をまたぐ決まりが無いので生成関数は無い）
type PlayerSpec struct {
	// 持てるデッキの数
	MaxDecks player.MaxDecks
	// 持てるアバターの数
	MaxAvatars player.MaxAvatars
}

// 対戦の spec。盤面（ボード）や部屋によらず、ゲーム全体で同じ値を使う。デッキの決まりも、デッキは対戦で使うものなので
// ここに入れる（「配る手札 ≦ デッキの合計」を spec の中で閉じるため。2026-12-12 オーナー）
type MatchSpec struct {
	// デッキのカードの合計の枚数（デッキはちょうどこの枚数にする）
	TotalCardCount card.DeckTotalCount
	// デッキに同じカードを入れられる枚数の上限
	MaxCardDuplicates card.MaxDeckQuantity
	// 対戦に参加できる人数の下限（この値を含む）
	MinPlayers MinPlayers
	// 対戦に参加できる人数の上限（この値を含む）
	MaxPlayers MaxPlayers
	// 手札の上限の枚数
	MaxHandCards MaxHandCards
	// 対戦の始めに配る手札の枚数
	StartingHandCards StartingHandCards
	// 順位（1 位から）ごとの戦利品のカードの枚数。順位より値が少なければ、下の順位は最後の値を使う
	RewardCardsByRank RewardCardsByRank
	// 土地のレベルごとの倍率（レベル 1 から）
	LandLevelMultipliers LandLevelMultipliers
	// 連鎖の数ごとの倍率（百分率。1 つから）。数が一覧より多ければ最後の値を使う
	ChainMultipliers ChainMultipliers
	// 土地の価値のうち、止まった人が払う割合（百分率）
	TollPercentage TollPercentage
	// 土地の価値のうち、手放したときに受け取る割合（百分率）
	RelinquishPercentage RelinquishPercentage
	// 地形効果で、土地のレベル 1 あたりに守る側の HP へ足す値
	TerrainBonusPerLevel TerrainBonusPerLevel
	// 支援効果で、侵略先の隣の領地 1 つあたりに攻める側の AT へ足す値
	AdjacentTerritoryBonus AdjacentTerritoryBonus
	// 周回回復の量（周回を終えたときに、その人の領地のクリーチャーの HP が回復する量。カードの HP まで）
	LapHitPointsRecovery LapHitPointsRecovery
	// 土地の属性を変える費用の、基本の値に掛ける倍率
	LandElementChangeMultiplier LandElementChangeMultiplier
	// 複属性の土地から変えるときの倍率
	MultiLandElementChangeMultiplier LandElementChangeMultiplier
}

// 対戦の値の型は gamerule に置く。対戦のモジュール（match）は参加者のデッキを写すため npcdeck を読み、npcdeck が gamerule を読むので、match に置くと循環する
var ErrMatchValueNotPositive = errors.New("game rule: match value must be at least 1")

// 対戦に参加できる人数の下限。1 以上
type MinPlayers int

func NewMinPlayers(value int) (MinPlayers, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: min players is %d", ErrMatchValueNotPositive, value)
	}
	return MinPlayers(value), nil
}

func (m MinPlayers) Int() int {
	return int(m)
}

// 対戦に参加できる人数の上限。1 以上
type MaxPlayers int

func NewMaxPlayers(value int) (MaxPlayers, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: max players is %d", ErrMatchValueNotPositive, value)
	}
	return MaxPlayers(value), nil
}

func (m MaxPlayers) Int() int {
	return int(m)
}

// 手札の上限の枚数。1 以上
type MaxHandCards int

func NewMaxHandCards(value int) (MaxHandCards, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: max hand cards is %d", ErrMatchValueNotPositive, value)
	}
	return MaxHandCards(value), nil
}

func (m MaxHandCards) Int() int {
	return int(m)
}

// 対戦の始めに配る手札の枚数。1 以上
type StartingHandCards int

func NewStartingHandCards(value int) (StartingHandCards, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: starting hand cards is %d", ErrMatchValueNotPositive, value)
	}
	return StartingHandCards(value), nil
}

func (s StartingHandCards) Int() int {
	return int(s)
}

// 戦利品のカードの枚数（1 つの順位の分）。1 以上
type RewardCards int

func NewRewardCards(value int) (RewardCards, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: reward cards is %d", ErrMatchValueNotPositive, value)
	}
	return RewardCards(value), nil
}

func (r RewardCards) Int() int {
	return int(r)
}

// 順位ごとの戦利品の枚数（1 位から）。1 つ以上
type RewardCardsByRank []RewardCards

var ErrRewardCardsByRankEmpty = errors.New("game rule: reward cards by rank must not be empty")

func NewRewardCardsByRank(values ...int) (RewardCardsByRank, error) {
	if len(values) == 0 {
		return nil, ErrRewardCardsByRankEmpty
	}
	counts := make(RewardCardsByRank, len(values))
	for i, value := range values {
		count, err := NewRewardCards(value)
		if err != nil {
			return nil, err
		}
		counts[i] = count
	}
	return counts, nil
}

// 土地のレベルごとの倍率（レベル 1 から）。1 つ以上で、どれも 1 以上
type LandLevelMultipliers []int

var ErrLandLevelMultipliersEmpty = errors.New("game rule: land level multipliers must not be empty")

func NewLandLevelMultipliers(values ...int) (LandLevelMultipliers, error) {
	if len(values) == 0 {
		return nil, ErrLandLevelMultipliersEmpty
	}
	for _, value := range values {
		if value < 1 {
			return nil, fmt.Errorf("%w: land level multiplier is %d", ErrMatchValueNotPositive, value)
		}
	}
	return slices.Clone(LandLevelMultipliers(values)), nil
}

// 連鎖の数ごとの倍率（百分率。1 つから）。1 つ以上で、どれも 1 以上
type ChainMultipliers []int

var ErrChainMultipliersEmpty = errors.New("game rule: chain multipliers must not be empty")

func NewChainMultipliers(values ...int) (ChainMultipliers, error) {
	if len(values) == 0 {
		return nil, ErrChainMultipliersEmpty
	}
	for _, value := range values {
		if value < 1 {
			return nil, fmt.Errorf("%w: chain multiplier is %d", ErrMatchValueNotPositive, value)
		}
	}
	return slices.Clone(ChainMultipliers(values)), nil
}

// 通行料の割合（百分率）。1 以上
type TollPercentage int

func NewTollPercentage(value int) (TollPercentage, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: toll percentage is %d", ErrMatchValueNotPositive, value)
	}
	return TollPercentage(value), nil
}

func (t TollPercentage) Int() int {
	return int(t)
}

// 手放すときの割合（百分率）。1 以上
type RelinquishPercentage int

func NewRelinquishPercentage(value int) (RelinquishPercentage, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: relinquish percentage is %d", ErrMatchValueNotPositive, value)
	}
	return RelinquishPercentage(value), nil
}

func (s RelinquishPercentage) Int() int {
	return int(s)
}

// 地形効果の、土地のレベル 1 あたりの HP。1 以上
type TerrainBonusPerLevel int

func NewTerrainBonusPerLevel(value int) (TerrainBonusPerLevel, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: terrain bonus per level is %d", ErrMatchValueNotPositive, value)
	}
	return TerrainBonusPerLevel(value), nil
}

func (t TerrainBonusPerLevel) Int() int {
	return int(t)
}

// 周回回復の量。1 以上
type LapHitPointsRecovery int

func NewLapHitPointsRecovery(value int) (LapHitPointsRecovery, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: lap hit points recovery is %d", ErrMatchValueNotPositive, value)
	}
	return LapHitPointsRecovery(value), nil
}

func (l LapHitPointsRecovery) Int() int {
	return int(l)
}

// 支援効果の、隣の領地 1 つあたりの AT。1 以上
type AdjacentTerritoryBonus int

func NewAdjacentTerritoryBonus(value int) (AdjacentTerritoryBonus, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: adjacent territory bonus is %d", ErrMatchValueNotPositive, value)
	}
	return AdjacentTerritoryBonus(value), nil
}

func (a AdjacentTerritoryBonus) Int() int {
	return int(a)
}

// 土地の属性を変える費用の、基本の値に掛ける倍率。1 以上
type LandElementChangeMultiplier int

func NewLandElementChangeMultiplier(value int) (LandElementChangeMultiplier, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: land element change multiplier is %d", ErrMatchValueNotPositive, value)
	}
	return LandElementChangeMultiplier(value), nil
}

func (l LandElementChangeMultiplier) Int() int {
	return int(l)
}

// 項目をまたぐ決まりごとに分けるのは、application 層が errors.Is でどの入力の項目の誤りかを分けられるようにするため
var (
	ErrMaxPlayersBelowMinPlayers = errors.New("game rule: max players must not be below min players")

	ErrStartingHandCardsAboveMaxHandCards = errors.New(
		"game rule: starting hand cards must not exceed max hand cards",
	)

	ErrStartingHandCardsAboveDeckTotalCount = errors.New(
		"game rule: starting hand cards must not exceed deck total card count",
	)
)

// 項目をまたぐ決まり（人数の最小 ≤ 最大、配る手札 ≤ 手札の上限・デッキの枚数）を確かめ、満たせばそのまま返す。1 以上は各値の生成関数が確かめる
func NewMatchSpec(spec MatchSpec) (MatchSpec, error) {
	var errs []error
	if spec.MinPlayers.Int() > spec.MaxPlayers.Int() {
		errs = append(errs, fmt.Errorf(
			"%w: max players %d, min players %d",
			ErrMaxPlayersBelowMinPlayers, spec.MaxPlayers, spec.MinPlayers,
		))
	}
	if spec.StartingHandCards.Int() > spec.MaxHandCards.Int() {
		errs = append(errs, fmt.Errorf(
			"%w: starting hand cards %d, max hand cards %d",
			ErrStartingHandCardsAboveMaxHandCards, spec.StartingHandCards, spec.MaxHandCards,
		))
	}
	if spec.StartingHandCards.Int() > spec.TotalCardCount.Int() {
		errs = append(errs, fmt.Errorf(
			"%w: starting hand cards %d, deck total card count %d",
			ErrStartingHandCardsAboveDeckTotalCount, spec.StartingHandCards, spec.TotalCardCount,
		))
	}
	// 各一覧の生成関数も空を断るが、生成関数を通さないゼロの値（nil）を渡されたときのためにここでも確かめる
	if len(spec.RewardCardsByRank) == 0 {
		errs = append(errs, ErrRewardCardsByRankEmpty)
	}
	if len(spec.LandLevelMultipliers) == 0 {
		errs = append(errs, ErrLandLevelMultipliersEmpty)
	}
	if len(spec.ChainMultipliers) == 0 {
		errs = append(errs, ErrChainMultipliersEmpty)
	}
	if len(errs) > 0 {
		return MatchSpec{}, errors.Join(errs...)
	}
	return spec, nil
}

// 一覧を持つので == で比べられない。同じ値の変更でイベントを作らないために使う
func (s MatchSpec) Equal(other MatchSpec) bool {
	return s.TotalCardCount == other.TotalCardCount && s.MaxCardDuplicates == other.MaxCardDuplicates &&
		s.MinPlayers == other.MinPlayers && s.MaxPlayers == other.MaxPlayers &&
		s.MaxHandCards == other.MaxHandCards && s.StartingHandCards == other.StartingHandCards &&
		slices.Equal(s.RewardCardsByRank, other.RewardCardsByRank) &&
		slices.Equal(s.LandLevelMultipliers, other.LandLevelMultipliers) &&
		slices.Equal(s.ChainMultipliers, other.ChainMultipliers) &&
		s.TollPercentage == other.TollPercentage && s.RelinquishPercentage == other.RelinquishPercentage &&
		s.TerrainBonusPerLevel == other.TerrainBonusPerLevel &&
		s.AdjacentTerritoryBonus == other.AdjacentTerritoryBonus &&
		s.LapHitPointsRecovery == other.LapHitPointsRecovery &&
		s.LandElementChangeMultiplier == other.LandElementChangeMultiplier &&
		s.MultiLandElementChangeMultiplier == other.MultiLandElementChangeMultiplier
}

// 定数で失敗しないため、呼ぶ側に error を返さず panic にする
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// 登録するときの値（登録の入力は名前だけで、値は登録のイベントがこの値を明示して持つ）。作るとき（とテストの用意）のほかは、
// この値を直接読まず登録したルールから読む（ここを読むと、値を変えても効かない所ができるため）
func DefaultPlayerSpec() PlayerSpec {
	return PlayerSpec{MaxDecks: must(player.NewMaxDecks(10)), MaxAvatars: must(player.NewMaxAvatars(5))}
}

// DefaultPlayerSpec と同じ扱いの、対戦の spec の既定の値
func DefaultMatchSpec() MatchSpec {
	return must(NewMatchSpec(MatchSpec{
		TotalCardCount:    must(card.NewDeckTotalCount(40)),
		MaxCardDuplicates: must(card.NewMaxDeckQuantity(4)),
		MinPlayers:        must(NewMinPlayers(2)),
		MaxPlayers:        must(NewMaxPlayers(4)),
		MaxHandCards:      must(NewMaxHandCards(6)),
		// 手札の上限 6 で、最初のターンに 1 枚引くとちょうど上限になる
		StartingHandCards: must(NewStartingHandCards(5)),
		// 仮の値（目標の魔力と順位で決める式は後で）。4 位以下は 1 枚
		RewardCardsByRank:      must(NewRewardCardsByRank(3, 2, 1, 1)),
		LandLevelMultipliers:   must(NewLandLevelMultipliers(1, 2, 4, 8, 16)),
		ChainMultipliers:       must(NewChainMultipliers(100, 150, 200, 250, 300)),
		TollPercentage:         must(NewTollPercentage(60)),
		RelinquishPercentage:   must(NewRelinquishPercentage(80)),
		TerrainBonusPerLevel:   must(NewTerrainBonusPerLevel(10)),
		AdjacentTerritoryBonus: must(NewAdjacentTerritoryBonus(10)),
		// 2026-11-16 オーナー（参考サイトに量の記載が無く、決めた値）
		LapHitPointsRecovery: must(NewLapHitPointsRecovery(10)),
		// 仮の値（2026-11-10 オーナー）
		LandElementChangeMultiplier:      must(NewLandElementChangeMultiplier(2)),
		MultiLandElementChangeMultiplier: must(NewLandElementChangeMultiplier(1)),
	}))
}
