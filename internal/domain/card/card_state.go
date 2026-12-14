package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// コマンドごとに、判断に要る値だけを持つ State を 1 つ置く（コマンドと境界・State・Evolve・Decide は 1 対 1 対 1。core#228）。
// 版・位置は持たない（保存の条件と画面と比べる位置は、境界が読んだイベントから作る）。
// 対象が無いことは State で表さず、Evolve が ErrCardNotFound を返す

// 登録の State。3 つの種類で判断は同じだが、コマンドごとに分ける
type CardRegisterCreatureState struct {
	// 発行した ID のカードがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかのカードが使っている
	NameUsed bool
}

type CardRegisterItemState struct {
	Registered bool
	NameUsed   bool
}

type CardRegisterSpellState struct {
	Registered bool
	NameUsed   bool
}

// 公開・使用不可の State。ライフサイクルの状態だけを持ち、性能は持たない（状態をほかの情報と依存させない。core#223）
type CardPublishState struct {
	Status Status
}

type CardRetireState struct {
	Status Status
}

// 性能を変える State。変える値の今の値だけを持つ（同じ値ならイベントを作らないため）

type CardChangeCostState struct {
	Cost Cost
}

type CardChangeRarityState struct {
	Rarity Rarity
}

// 種類だけの性能を変える State は、対象の種類かを持つ（違う種類なら Decide が断る）

type CardChangeCreatureElementsState struct {
	Creature bool
	Elements CreatureElements
}

type CardChangeCreatureStatsState struct {
	Creature  bool
	Attack    Attack
	HitPoints HitPoints
}

type CardChangeCreatureItemRestrictionsState struct {
	Creature         bool
	ItemRestrictions ItemRestrictions
}

type CardChangeCreaturePlacementRestrictionsState struct {
	Creature              bool
	PlacementRestrictions PlacementRestrictions
}

type CardChangeCreatureEffectsState struct {
	Creature bool
	Effects  effect.Effects
}

// 分類を変えるときは、今の効果を新しい分類で持てるかを見るので、効果も持つ
type CardChangeItemCategoryState struct {
	Item     bool
	Category ItemCategory
	Effects  effect.Effects
}

// 効果を変えるときは、今の分類で持てるかを見るので、分類も持つ
type CardChangeItemEffectsState struct {
	Item     bool
	Category ItemCategory
	Effects  effect.Effects
}

type CardChangeSpellEffectState struct {
	Spell  bool
	Effect effect.SpellEffect
}

// 種類ごとの性能。CreatureSpec・ItemSpec・SpellSpec のどれか。Evolve の中で今の性能を組み立てるのに使う
type Spec interface {
	isSpec()
}

type CreatureSpec struct {
	Elements              CreatureElements
	Attack                Attack
	HitPoints             HitPoints
	ItemRestrictions      ItemRestrictions
	PlacementRestrictions PlacementRestrictions
	Effects               effect.Effects
}

func (CreatureSpec) isSpec() {}

type ItemSpec struct {
	Category ItemCategory
	Effects  effect.Effects
}

func (ItemSpec) isSpec() {}

type SpellSpec struct {
	Effect effect.SpellEffect
}

func (SpellSpec) isSpec() {}
