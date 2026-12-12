package npcmindset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID は状態（初期状態・読んだ状態）が持つので、コマンドには持たせない

// 重みは渡さず、既定の値（すべて 1）で登録する。名前は名簿のコマンドで載せる
type NPCMindsetRegisterCommand struct {
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

// 入力は「この重みにする」で、種類のすべてを持つ。足りない・余分・知らない種類は ErrActionWeightsMismatch。
// 値の範囲は Weight の生成関数が確かめる
type NPCMindsetSetActionWeightsCommand struct {
	ActionWeights       ActionWeights
	ChangedByOperatorID operator.ID
}

// 採点基準ごとの重み。基準のすべてを持つ。足りない・余分・知らない基準は ErrCriterionWeightsMismatch
type NPCMindsetSetCriterionWeightsCommand struct {
	CriterionWeights    CriterionWeights
	ChangedByOperatorID operator.ID
}

type NPCMindsetPublishCommand struct {
	PublishedByOperatorID operator.ID
}

type NPCMindsetRetireCommand struct {
	RetiredByOperatorID operator.ID
}

type NPCMindsetDeleteCommand struct {
	DeletedByOperatorID operator.ID
}
