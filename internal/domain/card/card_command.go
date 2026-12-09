package card

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID は状態（初期状態・読んだ状態）が持つので、コマンドには持たせない

type CardRegisterCreatureCommand struct {
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

type CardRegisterItemCommand struct {
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

type CardRegisterSpellCommand struct {
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type CardPublishCommand struct {
	PublishedByOperatorID operator.ID
}

// 使用不可にする（公開中から）。使用不可なら何も変えない。準備中からはできない
type CardRetireCommand struct {
	RetiredByOperatorID operator.ID
}

// 性能を変える操作は、どれも準備中だけで、同じ値なら何も変えない

type CardChangeCostCommand struct {
	Cost                Cost
	ChangedByOperatorID operator.ID
}

type CardChangeRarityCommand struct {
	Rarity              Rarity
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureElementsCommand struct {
	Elements            CreatureElements
	ChangedByOperatorID operator.ID
}

// 画面で攻撃力と体力を並べて直すため、1 つの操作にまとめる
type CardChangeCreatureStatsCommand struct {
	Attack              Attack
	HitPoints           HitPoints
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureItemRestrictionsCommand struct {
	ItemRestrictions    ItemRestrictions
	ChangedByOperatorID operator.ID
}

type CardChangeCreaturePlacementRestrictionsCommand struct {
	PlacementRestrictions PlacementRestrictions
	ChangedByOperatorID   operator.ID
}

// 変えた後の並びの全体
type CardChangeCreatureEffectsCommand struct {
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

type CardChangeItemCategoryCommand struct {
	Category            ItemCategory
	ChangedByOperatorID operator.ID
}

// 変えた後の並びの全体
type CardChangeItemEffectsCommand struct {
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

// 変えた後の効果の全体（効果なしも含む）
type CardChangeSpellEffectCommand struct {
	Effect              effect.SpellEffect
	ChangedByOperatorID operator.ID
}
