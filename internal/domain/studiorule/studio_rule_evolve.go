package studiorule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今の値を組み立て、判断に要る値だけを State に写す。
// 複数のタグを 1 回で読むと、ほかのルールのイベントも並ぶので、部品は対象のタグを持つイベントだけを当てる

// name は登録する名前（名前のタグを読むため）
func EvolveStudioRuleRegister(
	studioRuleID ID, name Name, events []domain.RecordedEvent,
) (StudioRuleRegisterState, error) {
	registered, err := evolveRegistered(studioRuleID, events)
	if err != nil {
		return StudioRuleRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っているルールは見ない
	_, used, err := evolveNameUser(name, events)
	if err != nil {
		return StudioRuleRegisterState{}, err
	}
	return StudioRuleRegisterState{Registered: registered, NameUsed: used}, nil
}

func EvolveStudioRuleChangeBoardSpec(
	studioRuleID ID, events []domain.RecordedEvent,
) (StudioRuleChangeBoardSpecState, error) {
	spec, registered, err := evolveBoardSpec(studioRuleID, events)
	if err != nil {
		return StudioRuleChangeBoardSpecState{}, err
	}
	if !registered {
		return StudioRuleChangeBoardSpecState{}, ErrStudioRuleNotFound
	}
	return StudioRuleChangeBoardSpecState{Spec: spec}, nil
}

func EvolveStudioRuleBoardSpecRead(
	studioRuleID ID, events []domain.RecordedEvent,
) (StudioRuleBoardSpecReadState, error) {
	spec, registered, err := evolveBoardSpec(studioRuleID, events)
	if err != nil {
		return StudioRuleBoardSpecReadState{}, err
	}
	if !registered {
		return StudioRuleBoardSpecReadState{}, ErrStudioRuleNotFound
	}
	return StudioRuleBoardSpecReadState{Spec: spec}, nil
}

// ライフサイクルのタグを持つイベントは、登録のイベントだけ
func evolveRegistered(studioRuleID ID, events []domain.RecordedEvent) (bool, error) {
	registered := false
	tag := StudioRuleLifecycleTag(studioRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if _, ok := recorded.Event.(*StudioRuleRegisteredEvent); !ok || registered {
			return false, ErrInvalidStudioRuleState
		}
		registered = true
	}
	return registered, nil
}

func evolveBoardSpec(studioRuleID ID, events []domain.RecordedEvent) (BoardSpec, bool, error) {
	var spec BoardSpec
	registered := false
	tag := StudioRuleBoardSpecTag(studioRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *StudioRuleRegisteredEvent:
			if registered {
				return BoardSpec{}, false, ErrInvalidStudioRuleState
			}
			spec, registered = e.BoardSpec, true
		case *StudioRuleBoardSpecChangedEvent:
			if !registered {
				return BoardSpec{}, false, ErrInvalidStudioRuleState
			}
			spec = e.BoardSpec
		default:
			return BoardSpec{}, false, ErrInvalidStudioRuleState
		}
	}
	return spec, registered, nil
}
