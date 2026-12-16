package npcmindset

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今の重み・状態・名前を組み立て、判断に要る値だけを State に写す

func EvolveNPCMindsetRegister(
	npcMindsetID ID, name Name, events []domain.RecordedEvent,
) (NPCMindsetRegisterState, error) {
	_, registered, err := evolveActionWeights(npcMindsetID, events)
	if err != nil {
		return NPCMindsetRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っている思考パターンは見ない
	_, used, err := evolveNameUse(name, events)
	if err != nil {
		return NPCMindsetRegisterState{}, err
	}
	return NPCMindsetRegisterState{Registered: registered, NameUsed: used}, nil
}

func EvolveNPCMindsetSetActionWeights(
	npcMindsetID ID, events []domain.RecordedEvent,
) (NPCMindsetSetActionWeightsState, error) {
	weights, exists, err := evolveActionWeights(npcMindsetID, events)
	if err != nil {
		return NPCMindsetSetActionWeightsState{}, err
	}
	if !exists {
		return NPCMindsetSetActionWeightsState{}, ErrNPCMindsetNotFound
	}
	return NPCMindsetSetActionWeightsState{ActionWeights: weights}, nil
}

func EvolveNPCMindsetSetCriterionWeights(
	npcMindsetID ID, events []domain.RecordedEvent,
) (NPCMindsetSetCriterionWeightsState, error) {
	weights, exists, err := evolveCriterionWeights(npcMindsetID, events)
	if err != nil {
		return NPCMindsetSetCriterionWeightsState{}, err
	}
	if !exists {
		return NPCMindsetSetCriterionWeightsState{}, ErrNPCMindsetNotFound
	}
	return NPCMindsetSetCriterionWeightsState{CriterionWeights: weights}, nil
}

func EvolveNPCMindsetPublish(npcMindsetID ID, events []domain.RecordedEvent) (NPCMindsetPublishState, error) {
	status, err := existingStatus(npcMindsetID, events)
	return NPCMindsetPublishState{Status: status}, err
}

func EvolveNPCMindsetRetire(npcMindsetID ID, events []domain.RecordedEvent) (NPCMindsetRetireState, error) {
	status, err := existingStatus(npcMindsetID, events)
	return NPCMindsetRetireState{Status: status}, err
}

func EvolveNPCMindsetDelete(npcMindsetID ID, events []domain.RecordedEvent) (NPCMindsetDeleteState, error) {
	status, err := existingStatus(npcMindsetID, events)
	if err != nil {
		return NPCMindsetDeleteState{}, err
	}
	current, registered, err := evolveCurrentName(npcMindsetID, events)
	if err != nil {
		return NPCMindsetDeleteState{}, err
	}
	// 登録は思考パターンと名前を 1 回で保存するので、思考パターンがあれば名前もある
	if !registered {
		return NPCMindsetDeleteState{}, ErrInvalidNPCMindsetNameState
	}
	return NPCMindsetDeleteState{Status: status, Name: current}, nil
}

// ライフサイクルの状態。ほかのリソースの判断も、思考パターンが使えるかを読むのに使う（NPC のアバターに新しく割り当てる等）。
// 登録していない・削除したなら exists が false
func EvolveNPCMindsetLifecycleStatus(npcMindsetID ID, events []domain.RecordedEvent) (Status, bool, error) {
	var status Status
	registered, deleted := false, false
	tag := NPCMindsetLifecycleTag(npcMindsetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidNPCMindsetState
		}
		switch recorded.Event.(type) {
		case *NPCMindsetRegisteredEvent:
			if registered {
				return "", false, ErrInvalidNPCMindsetState
			}
			status, registered = StatusDraft, true
		case *NPCMindsetPublishedEvent:
			if !registered {
				return "", false, ErrInvalidNPCMindsetState
			}
			next, _, err := status.Publish()
			if err != nil {
				return "", false, err
			}
			status = next
		case *NPCMindsetRetiredEvent:
			if !registered {
				return "", false, ErrInvalidNPCMindsetState
			}
			next, _, err := status.Retire()
			if err != nil {
				return "", false, err
			}
			status = next
		case *NPCMindsetDeletedEvent:
			if !registered {
				return "", false, ErrInvalidNPCMindsetState
			}
			deleted = true
		default:
			return "", false, ErrInvalidNPCMindsetState
		}
	}
	return status, registered && !deleted, nil
}

func existingStatus(npcMindsetID ID, events []domain.RecordedEvent) (Status, error) {
	status, exists, err := EvolveNPCMindsetLifecycleStatus(npcMindsetID, events)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrNPCMindsetNotFound
	}
	return status, nil
}

// 行動の種類ごとの重みのタグを持つイベントだけを当てて、今の重みを作る。登録していない・削除したなら exists が false。
// 重みの map は写して持つ（イベントの map と同じものを持つと、片方を書き換えたときにもう片方も変わるため）
func evolveActionWeights(npcMindsetID ID, events []domain.RecordedEvent) (ActionWeights, bool, error) {
	var weights ActionWeights
	registered, deleted := false, false
	tag := NPCMindsetActionWeightsSpecTag(npcMindsetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidNPCMindsetState
		}
		switch e := recorded.Event.(type) {
		case *NPCMindsetRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidNPCMindsetState
			}
			weights, registered = maps.Clone(e.ActionWeights), true
		case *NPCMindsetActionWeightsChangedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCMindsetState
			}
			weights = maps.Clone(e.ActionWeights)
		case *NPCMindsetDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCMindsetState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidNPCMindsetState
		}
	}
	return weights, registered && !deleted, nil
}

// 採点基準ごとの重みについて、evolveActionWeights と同じ
func evolveCriterionWeights(npcMindsetID ID, events []domain.RecordedEvent) (CriterionWeights, bool, error) {
	var weights CriterionWeights
	registered, deleted := false, false
	tag := NPCMindsetCriterionWeightsSpecTag(npcMindsetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidNPCMindsetState
		}
		switch e := recorded.Event.(type) {
		case *NPCMindsetRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidNPCMindsetState
			}
			weights, registered = maps.Clone(e.CriterionWeights), true
		case *NPCMindsetCriterionWeightsChangedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCMindsetState
			}
			weights = maps.Clone(e.CriterionWeights)
		case *NPCMindsetDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCMindsetState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidNPCMindsetState
		}
	}
	return weights, registered && !deleted, nil
}
