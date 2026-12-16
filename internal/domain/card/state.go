package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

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

// 名前の名簿を、1 枚のカード（CardNameOwnerTag）と 1 つの名前（CardNameTag）のタグで読んだイベントから集め直したもの。
// entity と違い、始まりも自分のイベントも持たない。読んだタグの分だけが正しい（ほかのカード・名前のイベントは一部しか読んでいない）
type nameRoster struct {
	// 読んだカードの今の名前。名簿に載っていなければ registered が false
	current    Name
	registered bool
	// 読んだ名前を今使っているカード。誰も使っていなければ used が false
	user ID
	used bool
}

// 名簿の判定を通らずに、ほかのカードが使っている名前が入るのは、壊れた記録
func (r *nameRoster) use(cardID ID) error {
	if r.used && r.user != cardID {
		return ErrInvalidCardNameState
	}
	r.user, r.used = cardID, true
	return nil
}
