package npcmindset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 重みは渡さず、既定の値（すべて 1）で登録する。ID は識別子の発行で先に取るので、登録の前からコマンドが持つ
type NPCMindsetRegisterCommand struct {
	NPCMindsetID           ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 入力は「この重みにする」で、種類のすべてを持つ。足りない・余分・知らない種類は ErrActionWeightsMismatch。
// 値の範囲は Weight の生成関数が確かめる
type NPCMindsetSetActionWeightsCommand struct {
	NPCMindsetID        ID
	ActionWeights       ActionWeights
	ChangedByOperatorID operator.ID
}

// 採点基準ごとの重み。基準のすべてを持つ。足りない・余分・知らない基準は ErrCriterionWeightsMismatch
type NPCMindsetSetCriterionWeightsCommand struct {
	NPCMindsetID        ID
	CriterionWeights    CriterionWeights
	ChangedByOperatorID operator.ID
}

type NPCMindsetPublishCommand struct {
	NPCMindsetID          ID
	PublishedByOperatorID operator.ID
}

type NPCMindsetRetireCommand struct {
	NPCMindsetID        ID
	RetiredByOperatorID operator.ID
}

type NPCMindsetDeleteCommand struct {
	NPCMindsetID        ID
	DeletedByOperatorID operator.ID
}
