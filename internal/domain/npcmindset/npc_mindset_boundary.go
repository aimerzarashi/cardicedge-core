package npcmindset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの境界

// 登録の境界。書くタグは、発行した ID の 2 つの重み・ライフサイクルの状態・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func NPCMindsetRegisterBoundary(npcMindsetID ID, name Name) domain.Boundary[NPCMindsetRegisterState] {
	writeTags := []domain.Tag{
		NPCMindsetActionWeightsSpecTag(npcMindsetID),
		NPCMindsetCriterionWeightsSpecTag(npcMindsetID),
		NPCMindsetLifecycleTag(npcMindsetID),
		NPCMindsetNameTag(name),
		NPCMindsetNameOwnerTag(npcMindsetID),
	}
	return domain.NewBoundary(writeTags, nil, func(events []domain.RecordedEvent) (NPCMindsetRegisterState, error) {
		return EvolveNPCMindsetRegister(npcMindsetID, name, events)
	})
}

// 2 つの重み・公開・使用不可はそれぞれのタグだけに書く（互いに衝突させず、互いの revision も古くしない）

func NPCMindsetSetActionWeightsBoundary(npcMindsetID ID) domain.Boundary[NPCMindsetSetActionWeightsState] {
	return domain.NewBoundary(
		[]domain.Tag{NPCMindsetActionWeightsSpecTag(npcMindsetID)}, nil,
		func(events []domain.RecordedEvent) (NPCMindsetSetActionWeightsState, error) {
			return EvolveNPCMindsetSetActionWeights(npcMindsetID, events)
		},
	)
}

func NPCMindsetSetCriterionWeightsBoundary(npcMindsetID ID) domain.Boundary[NPCMindsetSetCriterionWeightsState] {
	return domain.NewBoundary(
		[]domain.Tag{NPCMindsetCriterionWeightsSpecTag(npcMindsetID)}, nil,
		func(events []domain.RecordedEvent) (NPCMindsetSetCriterionWeightsState, error) {
			return EvolveNPCMindsetSetCriterionWeights(npcMindsetID, events)
		},
	)
}

func NPCMindsetPublishBoundary(npcMindsetID ID) domain.Boundary[NPCMindsetPublishState] {
	return domain.NewBoundary(
		[]domain.Tag{NPCMindsetLifecycleTag(npcMindsetID)}, nil,
		func(events []domain.RecordedEvent) (NPCMindsetPublishState, error) {
			return EvolveNPCMindsetPublish(npcMindsetID, events)
		},
	)
}

func NPCMindsetRetireBoundary(npcMindsetID ID) domain.Boundary[NPCMindsetRetireState] {
	return domain.NewBoundary(
		[]domain.Tag{NPCMindsetLifecycleTag(npcMindsetID)}, nil,
		func(events []domain.RecordedEvent) (NPCMindsetRetireState, error) {
			return EvolveNPCMindsetRetire(npcMindsetID, events)
		},
	)
}

// 削除はすべての面を終えるので、2 つの重み・ライフサイクルの状態・名前の持ち主のタグに書き、どれかが画面の見た時点より後に
// 変わっていれば断る。今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.WriteVersions）
func NPCMindsetDeleteBoundary(npcMindsetID ID) domain.Boundary[NPCMindsetDeleteState] {
	writeTags := []domain.Tag{
		NPCMindsetActionWeightsSpecTag(npcMindsetID),
		NPCMindsetCriterionWeightsSpecTag(npcMindsetID),
		NPCMindsetLifecycleTag(npcMindsetID),
		NPCMindsetNameOwnerTag(npcMindsetID),
	}
	return domain.NewBoundary(writeTags, nil, func(events []domain.RecordedEvent) (NPCMindsetDeleteState, error) {
		return EvolveNPCMindsetDelete(npcMindsetID, events)
	})
}
