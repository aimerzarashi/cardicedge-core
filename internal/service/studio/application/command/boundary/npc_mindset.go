package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 思考パターン 1 つの行動の種類ごとの重みの境界。重みを変える操作が使う。登録されていない・削除したなら npcmindset.ErrNPCMindsetNotFound
func NPCMindsetActionWeights(npcMindsetID npcmindset.ID) Boundary[npcmindset.NPCMindsetActionWeights] {
	return Boundary[npcmindset.NPCMindsetActionWeights]{
		tags: []domain.Tag{npcmindset.NPCMindsetActionWeightsSpecTag(npcMindsetID)},
		evolve: func(events []domain.RecordedEvent) (npcmindset.NPCMindsetActionWeights, error) {
			state, err := npcmindset.EvolveNPCMindsetActionWeights(npcmindset.NPCMindsetActionWeightsInitialState(npcMindsetID), events)
			if err != nil {
				return npcmindset.NPCMindsetActionWeights{}, err
			}
			current, ok := state.(npcmindset.NPCMindsetActionWeights)
			if !ok {
				return npcmindset.NPCMindsetActionWeights{}, npcmindset.ErrNPCMindsetNotFound
			}
			return current, nil
		},
		position: func(state npcmindset.NPCMindsetActionWeights) int64 { return state.Position },
	}
}

// 思考パターン 1 つの採点基準ごとの重みの境界。重みを変える操作が使う。登録されていない・削除したなら npcmindset.ErrNPCMindsetNotFound
func NPCMindsetCriterionWeights(npcMindsetID npcmindset.ID) Boundary[npcmindset.NPCMindsetCriterionWeights] {
	return Boundary[npcmindset.NPCMindsetCriterionWeights]{
		tags: []domain.Tag{npcmindset.NPCMindsetCriterionWeightsSpecTag(npcMindsetID)},
		evolve: func(events []domain.RecordedEvent) (npcmindset.NPCMindsetCriterionWeights, error) {
			state, err := npcmindset.EvolveNPCMindsetCriterionWeights(npcmindset.NPCMindsetCriterionWeightsInitialState(npcMindsetID), events)
			if err != nil {
				return npcmindset.NPCMindsetCriterionWeights{}, err
			}
			current, ok := state.(npcmindset.NPCMindsetCriterionWeights)
			if !ok {
				return npcmindset.NPCMindsetCriterionWeights{}, npcmindset.ErrNPCMindsetNotFound
			}
			return current, nil
		},
		position: func(state npcmindset.NPCMindsetCriterionWeights) int64 { return state.Position },
	}
}

// 思考パターン 1 つのライフサイクルの状態の境界。公開・使用不可が使う。登録されていない・削除したなら npcmindset.ErrNPCMindsetNotFound
func NPCMindsetLifecycle(npcMindsetID npcmindset.ID) Boundary[npcmindset.NPCMindsetLifecycle] {
	return Boundary[npcmindset.NPCMindsetLifecycle]{
		tags: []domain.Tag{npcmindset.NPCMindsetLifecycleTag(npcMindsetID)},
		evolve: func(events []domain.RecordedEvent) (npcmindset.NPCMindsetLifecycle, error) {
			state, err := npcmindset.EvolveNPCMindsetLifecycle(npcmindset.NPCMindsetLifecycleInitialState(npcMindsetID), events)
			if err != nil {
				return npcmindset.NPCMindsetLifecycle{}, err
			}
			current, ok := state.(npcmindset.NPCMindsetLifecycle)
			if !ok {
				return npcmindset.NPCMindsetLifecycle{}, npcmindset.ErrNPCMindsetNotFound
			}
			return current, nil
		},
		position: func(state npcmindset.NPCMindsetLifecycle) int64 { return state.Position },
	}
}

// 名前の名簿の境界。名前を変える操作が使う。読み方と比べる位置は CardName と同じ
func NPCMindsetName(npcMindsetID npcmindset.ID, name npcmindset.Name) Boundary[npcmindset.NPCMindsetNameState] {
	return Boundary[npcmindset.NPCMindsetNameState]{
		tags: []domain.Tag{npcmindset.NPCMindsetNameOwnerTag(npcMindsetID), npcmindset.NPCMindsetNameTag(name)},
		evolve: func(events []domain.RecordedEvent) (npcmindset.NPCMindsetNameState, error) {
			return npcmindset.EvolveNPCMindsetName(npcMindsetID, name, events)
		},
		position: func(state npcmindset.NPCMindsetNameState) int64 { return state.Position },
	}
}
