package card

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/element"
)

// クリーチャー・アイテム・スペルで 1 つの entity の種類。種類は登録のイベントで決まる（core#222。v0.21.0 は種類ごとの集約で、
// 公開 ID から種類を引いて振り分けていた）
type ID int64

var entityType = domain.NewEntityType("Card")

func (ID) EntityType() domain.EntityType {
	return entityType
}

func (id ID) Int64() int64 {
	return int64(id)
}

func NewID(value int64) (ID, error) {
	if value <= 0 {
		return 0, errors.New("card id must be positive")
	}
	return ID(value), nil
}

const MaxNameLength = 50

type Name string

// 長さは正規化する前の値（表示する値）で数える。NFKC は「㍿」を「株式会社」にするように長くなる文字があり、
// 正規化した値で数えると、見た目の文字数と上限が食い違うため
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

// カードの状態。準備中は自由に変えられてデッキに入れられず、公開中はデッキに入れられ、
// 使用不可は新しくデッキに入れられない（プレイヤーが持っているカードは使い続けられる）。
// 公開中 → 準備中に戻せないのは、デッキに入れた・game に写した中身が途中で変わるため。変えたいなら使用不可にして新しく作る
type Status string

const (
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
	StatusRetired   Status = "retired"
)

// DB の cards.status など、外から来た値を状態にする
func NewStatus(value string) (Status, error) {
	status := Status(value)
	switch status {
	case StatusDraft, StatusPublished, StatusRetired:
		return status, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrStatusUnknown, value)
	}
}

func (s Status) String() string {
	return string(s)
}

// 公開した後の状態と、状態が変わるか。準備中・使用不可からは公開中にでき、公開中にもう一度公開しても変わらない
func (s Status) Publish() (Status, bool, error) {
	switch s {
	case StatusDraft, StatusRetired:
		return StatusPublished, true, nil
	case StatusPublished:
		return StatusPublished, false, nil
	default:
		return s, false, ErrStatusUnknown
	}
}

// 使用不可にした後の状態と、状態が変わるか。一度も公開していない準備中のカードは、使用不可（使えなくした）ではなく
// 準備中のままなので、使用不可にできない。使用不可にもう一度しても変わらない
func (s Status) Retire() (Status, bool, error) {
	switch s {
	case StatusPublished:
		return StatusRetired, true, nil
	case StatusRetired:
		return StatusRetired, false, nil
	case StatusDraft:
		return s, false, ErrInvalidStatusTransition
	default:
		return s, false, ErrStatusUnknown
	}
}

// カードを使うのに払う魔力。0 以上（マナのように 0 のカードがある）。上限は持たない（決まりから導ける値が無いため）
type Cost int

// 登録の直後のコスト（2026-11-07 オーナー）。登録のイベントが値を明示して持つので、変えても過去のカードは変わらない
const DefaultCost Cost = 10

func NewCost(value int) (Cost, error) {
	if value < 0 {
		return 0, ErrCostNegative
	}
	return Cost(value), nil
}

func (c Cost) Int() int {
	return int(c)
}

// 希少度（画面では N・S・R・E）。上下の順は戦利品のパックで使うときに決める（2026-11-07 オーナー）ため、比べる関数は持たない
type Rarity string

const (
	RarityNormal  Rarity = "normal"
	RarityStrange Rarity = "strange"
	RarityRare    Rarity = "rare"
	RarityExtra   Rarity = "extra"
)

// 登録の直後の希少度（2026-11-07 オーナー）
const DefaultRarity = RarityNormal

func NewRarity(value string) (Rarity, error) {
	rarity := Rarity(value)
	switch rarity {
	case RarityNormal, RarityStrange, RarityRare, RarityExtra:
		return rarity, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrRarityUnknown, value)
	}
}

func (r Rarity) String() string {
	return string(r)
}

// アイテムの分類（武器・防具・巻物。2026-11-07 オーナー）。アイテムの性能で、クリーチャーのアイテム制限（使えないカードの分類）でも使う
type ItemCategory string

const (
	ItemCategoryWeapon ItemCategory = "weapon"
	ItemCategoryArmor  ItemCategory = "armor"
	ItemCategoryScroll ItemCategory = "scroll"
)

// 登録の直後の分類（2026-11-07 オーナー）
const DefaultItemCategory = ItemCategoryWeapon

func NewItemCategory(value string) (ItemCategory, error) {
	switch category := ItemCategory(value); category {
	case ItemCategoryWeapon, ItemCategoryArmor, ItemCategoryScroll:
		return category, nil
	}
	return "", fmt.Errorf("%w: %q", ErrItemCategoryUnknown, value)
}

func (c ItemCategory) String() string {
	return string(c)
}

// 保存の並び（火・地・水・風）。複数持つときはこの順にそろえ、入力の並びが違うだけの同じ集合を別の値にしない
var canonicalCreatureElements = []element.Creature{
	element.CreatureFire, element.CreatureEarth, element.CreatureWater, element.CreatureWind,
}

// クリーチャーが持つ属性の集合。無だけを単独で持つか、火・地・水・風から 1〜4 つ（重複なし）を持つ。
// 並びは火・地・水・風に固定する。値の比較は Equal（スライスなので == は使えない）
type CreatureElements []element.Creature

// 登録の直後の属性（無。2026-11-07 オーナー）。登録のイベントが値を明示して持つので、変えても過去のカードは変わらない。
// 共有のスライスを変えられないよう、呼ぶたびに作る
func DefaultCreatureElements() CreatureElements {
	return CreatureElements{element.CreatureNeutral}
}

func NewCreatureElements(values []string) (CreatureElements, error) {
	if len(values) == 0 {
		return nil, ErrCreatureElementsEmpty
	}
	selected := map[element.Creature]bool{}
	for _, value := range values {
		creatureElement, err := element.NewCreature(value)
		if err != nil {
			return nil, fmt.Errorf("%w: %q", ErrCreatureElementUnknown, value)
		}
		if selected[creatureElement] {
			return nil, fmt.Errorf("%w: %q", ErrCreatureElementsDuplicated, value)
		}
		selected[creatureElement] = true
	}
	if selected[element.CreatureNeutral] {
		if len(values) > 1 {
			return nil, ErrCreatureElementsNeutralMixed
		}
		return CreatureElements{element.CreatureNeutral}, nil
	}
	elements := make(CreatureElements, 0, len(values))
	for _, creatureElement := range canonicalCreatureElements {
		if selected[creatureElement] {
			elements = append(elements, creatureElement)
		}
	}
	return elements, nil
}

func (e CreatureElements) Strings() []string {
	values := make([]string, len(e))
	for i, creatureElement := range e {
		values[i] = creatureElement.String()
	}
	return values
}

func (e CreatureElements) Equal(other CreatureElements) bool {
	return slices.Equal(e, other)
}

// 攻撃力（AT）。0 以上（0 のカードがある）。上限は持たない（決まりから導ける値が無いため）
type Attack int

// 登録の直後の攻撃力（2026-11-07 オーナー）
const DefaultAttack Attack = 10

func NewAttack(value int) (Attack, error) {
	if value < 0 {
		return 0, ErrAttackNegative
	}
	return Attack(value), nil
}

func (a Attack) Int() int {
	return int(a)
}

// 体力（HP）。1 以上（0 だと出した直後に倒れるため）。上限は持たない
type HitPoints int

// 登録の直後の体力（2026-11-07 オーナー）
const DefaultHitPoints HitPoints = 10

func NewHitPoints(value int) (HitPoints, error) {
	if value < 1 {
		return 0, ErrHitPointsTooSmall
	}
	return HitPoints(value), nil
}

func (h HitPoints) Int() int {
	return int(h)
}

// 配置制限。クリーチャーは、制限の属性の土地では活動できない（配置・侵略・交換・移動で入れず、いる土地の属性をその属性に変えられない）。
// 活動できない土地の属性を 0〜4 個（火・地・水・風。無・複は土地の属性としてあるが制限の値に無いので持てない。
// 重複なし）。並びは火・地・水・風に固定する。値は土地の属性（クリーチャーの属性ではない。2026-11-15 オーナー。core#178）。
// 制限が無いときも nil でなく空にする（理由は ItemRestrictions と同じ）
type PlacementRestrictions []element.Land

// 配置制限の保存の並び
var canonicalPlacementRestrictions = []element.Land{
	element.LandFire, element.LandEarth, element.LandWater, element.LandWind,
}

// 登録の直後の配置制限（無し）。共有のスライスを変えられないよう、呼ぶたびに作る
func DefaultPlacementRestrictions() PlacementRestrictions {
	return PlacementRestrictions{}
}

func NewPlacementRestrictions(values []string) (PlacementRestrictions, error) {
	selected := map[element.Land]bool{}
	for _, value := range values {
		land, err := element.NewLand(value)
		if err != nil || !slices.Contains(canonicalPlacementRestrictions, land) {
			return nil, fmt.Errorf("%w: %q", ErrPlacementRestrictionUnknown, value)
		}
		if selected[land] {
			return nil, fmt.Errorf("%w: %q", ErrPlacementRestrictionsDuplicated, value)
		}
		selected[land] = true
	}
	restrictions := make(PlacementRestrictions, 0, len(values))
	for _, land := range canonicalPlacementRestrictions {
		if selected[land] {
			restrictions = append(restrictions, land)
		}
	}
	return restrictions, nil
}

func (r PlacementRestrictions) Strings() []string {
	values := make([]string, len(r))
	for i, land := range r {
		values[i] = land.String()
	}
	return values
}

func (r PlacementRestrictions) Equal(other PlacementRestrictions) bool {
	return slices.Equal(r, other)
}

// アイテム制限の保存の並び（武器・防具・巻物）。入力の並びが違うだけの同じ集合を別の値にしない
var canonicalItemRestrictions = []ItemCategory{ItemCategoryWeapon, ItemCategoryArmor, ItemCategoryScroll}

// アイテム制限。クリーチャーは、制限の分類のアイテムを使えない。
// 使えないカードの分類を 0〜3 個（重複なし）。並びは武器・防具・巻物に固定する。値の比較は Equal
// （スライスなので == は使えない）。制限が無いときも nil でなく空にする（JSON を null でなく [] にし、読む側が項目の欠けと見分けるため）
type ItemRestrictions []ItemCategory

// 登録の直後のアイテム制限（無し）。共有のスライスを変えられないよう、呼ぶたびに作る
func DefaultItemRestrictions() ItemRestrictions {
	return ItemRestrictions{}
}

func NewItemRestrictions(values []string) (ItemRestrictions, error) {
	selected := map[ItemCategory]bool{}
	for _, value := range values {
		restriction, err := NewItemCategory(value)
		if err != nil {
			return nil, fmt.Errorf("%w: %q", ErrItemRestrictionUnknown, value)
		}
		if selected[restriction] {
			return nil, fmt.Errorf("%w: %q", ErrItemRestrictionsDuplicated, value)
		}
		selected[restriction] = true
	}
	restrictions := make(ItemRestrictions, 0, len(values))
	for _, restriction := range canonicalItemRestrictions {
		if selected[restriction] {
			restrictions = append(restrictions, restriction)
		}
	}
	return restrictions, nil
}

func (r ItemRestrictions) Strings() []string {
	values := make([]string, len(r))
	for i, restriction := range r {
		values[i] = restriction.String()
	}
	return values
}

func (r ItemRestrictions) Equal(other ItemRestrictions) bool {
	return slices.Equal(r, other)
}

// クリーチャーが持てる効果の種類（選べる効果の表）。見本のカードで使う種類だけを入れ、新しい種類は足すときに議論する
// （2026-11-15 オーナー。core#178。効果の型と定義は effect、どの持ち主が何を持てるかは持ち主の側）。
// 能力の言葉との対応: 戦闘中の増減 → AT・HP の増減、戦闘中のランダム → AT・HP の上書き（範囲）、先制・後手 → 先に・後に攻撃する、
// 攻撃無効 → 受けるダメージを 0 にする、防御型 → 侵略できない・移動できない、援護 → 手札のクリーチャーをアイテムとして使える
var creatureAllowedEffectKinds = []effect.Kind{
	effect.KindAttackModifier, effect.KindHitPointsModifier, effect.KindAttackOverride, effect.KindHitPointsOverride,
	effect.KindStrikeFirst, effect.KindStrikeLast, effect.KindNullifyReceivedDamage, effect.KindTollMultiplier,
	effect.KindForbidInvasion, effect.KindForbidMovement, effect.KindReturnToHandOnDestruction,
	effect.KindGainMagicOnDestruction, effect.KindUseCreatureAsItem,
}

// クリーチャーが持てる効果の種類（選べる効果の表の並び）。studio の画面が、選べるものだけを出すのに使う
func CreatureAllowedEffectKinds() []effect.Kind {
	return slices.Clone(creatureAllowedEffectKinds)
}

// 持てない効果の種類は ErrCreatureEffectNotAllowed、先に攻撃すると後に攻撃するを一緒に持つのは ErrCreatureEffectsConflicted
// （2026-11-11 オーナー。core#158）。同じ種類を重ねて持つのは認める（アイテムと同じ。制約の「または」を効果を並べて表すため）
func checkCreatureEffects(effects effect.Effects) error {
	if kind, found := effects.NotAllowed(creatureAllowedEffectKinds); found {
		return fmt.Errorf("%w: %q", ErrCreatureEffectNotAllowed, kind)
	}
	if effects.Has(effect.KindStrikeFirst) && effects.Has(effect.KindStrikeLast) {
		return ErrCreatureEffectsConflicted
	}
	return nil
}

// アイテムの分類ごとに持てる効果の種類（選べる効果の表）。見本のカードで使う組み合わせだけを入れ、新しい組み合わせは足すときに議論する
// （2026-11-14 オーナー。設計メモ「能力の作りの見直し」）
var itemAllowedEffectKinds = map[ItemCategory][]effect.Kind{
	ItemCategoryWeapon: {effect.KindAttackModifier, effect.KindAttackMultiplier},
	ItemCategoryArmor:  {effect.KindHitPointsModifier},
	ItemCategoryScroll: {
		effect.KindAttackOverride, effect.KindAttackMultiplier, effect.KindNullifyOpponentTerrainEffect,
	},
}

// その分類で持てる効果の種類（選べる効果の表の並び）。studio の画面が、選べるものだけを出すのに使う
func ItemAllowedEffectKinds(category ItemCategory) []effect.Kind {
	return slices.Clone(itemAllowedEffectKinds[category])
}

// 同じカードをデッキに入れられる上限の枚数（game_rules の Deck.MaxCardDuplicates）。1 以上
type MaxDeckQuantity int

func NewMaxDeckQuantity(value int) (MaxDeckQuantity, error) {
	if value <= 0 {
		return 0, ErrQuantityNotPositive
	}
	return MaxDeckQuantity(value), nil
}

func (m MaxDeckQuantity) Int() int {
	return int(m)
}

// デッキに入れるカードの枚数。1 以上で、上限を超えない（デッキから外すことは枚数ではなく、コマンドの入力の側で表す）。
//
// 上限を確かめるのは作るとき（コマンド）だけで、保存済みのイベントを読み直すときは確かめない（JSON をそのまま読む）。
// ルールを変えても、すでにあるデッキを読めるようにするため。上限を引数で受け取るのは、確かめずに作れないようにするため
type DeckQuantity int

func NewDeckQuantity(value int, max MaxDeckQuantity) (DeckQuantity, error) {
	if value <= 0 {
		return 0, ErrQuantityNotPositive
	}
	if value > max.Int() {
		return 0, ErrDeckQuantityOverMax
	}
	return DeckQuantity(value), nil
}

func (q DeckQuantity) Int() int {
	return int(q)
}

// 差分を足した後の枚数。0 になったら remains が false（デッキから外れる）。デッキに無いカードの現在の枚数は、ゼロ値（0）で渡す。
// イベントを読み直して状態を作るときに使うため、上限は確かめない（NewDeckQuantity と同じ理由）
func (q DeckQuantity) Add(delta int) (next DeckQuantity, remains bool, err error) {
	total := q.Int() + delta
	switch {
	case total < 0:
		return 0, false, ErrQuantityNotPositive
	case total == 0:
		return 0, false, nil
	default:
		return DeckQuantity(total), true, nil
	}
}

// デッキに入れるカードの合計の枚数（game_rules の Deck.TotalCardCount。デッキはちょうどこの枚数にする）。1 以上。
// カードをデッキに入れる枚数の決まりの持ち主は card のため、枚数の型（MaxDeckQuantity）と並べてここに置く
type DeckTotalCount int

func NewDeckTotalCount(value int) (DeckTotalCount, error) {
	if value <= 0 {
		return 0, ErrDeckTotalCountNotPositive
	}
	return DeckTotalCount(value), nil
}

func (c DeckTotalCount) Int() int {
	return int(c)
}
