// 属性のうち、カードと効果が共に使うクリーチャーの属性だけを置く。カードは効果を持ち（card → effect）、効果もクリーチャーの属性で
// 対象を決めるので、card に置くと循環する。属性 1 つの型だけを置き、集合の決まり（いくつ持てるか・組み合わせ）は持ち主の側に置く
// （2026-11-15 オーナー。core#178）。土地の属性はマスの属性（board.LandElement）と配置制限（card.PlacementRestriction）で
// 意味も値も違うので、ここで共有しない（2026-12-19 オーナー）
package element

import "fmt"

// クリーチャーの属性 1 つ。火・地・水・風と、どれでもない無
type Creature string

const (
	CreatureFire    Creature = "fire"
	CreatureEarth   Creature = "earth"
	CreatureWater   Creature = "water"
	CreatureWind    Creature = "wind"
	CreatureNeutral Creature = "neutral"
)

func NewCreature(value string) (Creature, error) {
	switch creature := Creature(value); creature {
	case CreatureFire, CreatureEarth, CreatureWater, CreatureWind, CreatureNeutral:
		return creature, nil
	}
	return "", fmt.Errorf("%w: %q", ErrCreatureUnknown, value)
}

func (c Creature) String() string {
	return string(c)
}
