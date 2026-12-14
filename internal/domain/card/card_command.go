package card

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID はコマンドが持つ（State は判断に要る値だけを持ち、ID を持たない。core#228）

// 登録はカードと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）
type CardRegisterCreatureCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

type CardRegisterItemCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

type CardRegisterSpellCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type CardPublishCommand struct {
	CardID                ID
	PublishedByOperatorID operator.ID
}

// 使用不可にする（公開中から）。使用不可なら何も変えない。準備中からはできない
type CardRetireCommand struct {
	CardID              ID
	RetiredByOperatorID operator.ID
}

// 性能を変える操作は、どの状態のカードにもでき、同じ値なら何も変えない

type CardChangeCostCommand struct {
	CardID              ID
	Cost                Cost
	ChangedByOperatorID operator.ID
}

type CardChangeRarityCommand struct {
	CardID              ID
	Rarity              Rarity
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureElementsCommand struct {
	CardID              ID
	Elements            CreatureElements
	ChangedByOperatorID operator.ID
}

// 画面で攻撃力と体力を並べて直すため、1 つの操作にまとめる
type CardChangeCreatureStatsCommand struct {
	CardID              ID
	Attack              Attack
	HitPoints           HitPoints
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureItemRestrictionsCommand struct {
	CardID              ID
	ItemRestrictions    ItemRestrictions
	ChangedByOperatorID operator.ID
}

type CardChangeCreaturePlacementRestrictionsCommand struct {
	CardID                ID
	PlacementRestrictions PlacementRestrictions
	ChangedByOperatorID   operator.ID
}

// 変えた後の並びの全体
type CardChangeCreatureEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

type CardChangeItemCategoryCommand struct {
	CardID              ID
	Category            ItemCategory
	ChangedByOperatorID operator.ID
}

// 変えた後の並びの全体
type CardChangeItemEffectsCommand struct {
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

// 変えた後の効果の全体（効果なしも含む）
type CardChangeSpellEffectCommand struct {
	CardID              ID
	Effect              effect.SpellEffect
	ChangedByOperatorID operator.ID
}
