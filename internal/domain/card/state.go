package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// ライフサイクル（登録・公開・使用不可）の状態。状態ごとの型の和で、Decide が型で「無い」を見分ける（有るかを bool で
// 持つと、無いときの Status が意味の無い値になるため）。カードは削除が無いので、終わりの状態は無い
type Lifecycle interface {
	IsTerminal() bool
}

// まだ登録されていない（initialState）
type Unregistered struct{}

func (Unregistered) IsTerminal() bool {
	return false
}

type Registered struct {
	Status Status
}

func (Registered) IsTerminal() bool {
	return false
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

// 名前の名簿を、1 枚のカード（NameOwnerTag）と 1 つの名前（NameTag）のタグで読んだイベントから集め直したもの。
// entity と違い、始まりも自分のイベントも持たない。読んだタグの分だけが正しい（ほかのカード・名前のイベントは一部しか読んでいない）
type nameRoster struct {
	// 読んだカードの今の名前。名簿に載っていなければ registered が false
	current    Name
	registered bool
	// 読んだ名前を今使っているカード。誰も使っていなければ used が false
	user ID
	used bool
}
