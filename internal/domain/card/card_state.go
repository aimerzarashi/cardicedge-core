package card

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type CardState interface {
	domain.State
	isCardState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredCard struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredCard) isCardState() {}

func (s UnregisteredCard) GetVersions() domain.Versions {
	return s.Versions
}

// 状態・コスト・希少度は 3 種類で同じ決まりなので 1 回だけ持ち、種類による違いは Spec にだけ置く
// （種類ごとに State の型を並べると、共通の操作が 3 つの型への分岐になるため）
type Card struct {
	ID       ID
	PublicID uuid.UUID
	Status   Status
	Cost     Cost
	Rarity   Rarity
	Spec     Spec
	Versions domain.Versions
	// 最後に当てたイベントの位置。画面の revision（タグの版にしないのは、read model の行が複数のタグのイベントで書き換わりうるため、
	// どのタグの版かを決められないから。位置ならタグによらず、どのイベントの時点かが 1 つに決まる。core#222）
	Position int64
}

func (Card) isCardState() {}

func (s Card) GetVersions() domain.Versions {
	return s.Versions
}

// 種類ごとの性能。CreatureSpec・ItemSpec・SpellSpec のどれか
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

// 新しいカードは、自分のタグの版 0 から始まる
func CardInitialState(cardID ID) CardState {
	return UnregisteredCard{ID: cardID, Versions: domain.NewVersions(CardTag(cardID))}
}
