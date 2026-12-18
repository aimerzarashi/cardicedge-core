package studiorule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 部品は対象のタグを持つイベントだけを当てる（複数のタグを 1 回で読むと、ほかのルールのイベントも並ぶため）。
// Evolve は事実を当てるだけで、並びは確かめない（防ぐのは Decide）。知らない種類のイベントだけを誤りにする

// ライフサイクルのタグを持つイベントは、登録のイベントだけ
func EvolveLifecycle(studioRuleID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(studioRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if _, ok := recorded.Event.(*RegisteredEvent); !ok {
			return nil, ErrInvalidStudioRuleState
		}
		lifecycle = Registered{}
	}
	return lifecycle, nil
}

// ほかのコマンドに渡すためにボードの spec を読む（StudioRuleHandler.GetDefault）ので公開する
func EvolveBoardSpec(studioRuleID ID, events []domain.RecordedEvent) (BoardSpec, error) {
	var spec BoardSpec
	tag := BoardSpecTag(studioRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			spec = e.BoardSpec
		case *BoardSpecChangedEvent:
			spec = e.BoardSpec
		default:
			return BoardSpec{}, ErrInvalidStudioRuleState
		}
	}
	return spec, nil
}

// 名前から使っているルールを引く（登録の判断と、StudioRuleHandler.GetDefault が使う）。
// 名簿には始まりが無く、最初のイベントがどのルールのものかも決まっていない
func EvolveNameUser(name Name, events []domain.RecordedEvent) (NameUserState, error) {
	var state NameUserState
	tag := NameTag(name)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		e, ok := recorded.Event.(*NameRegisteredEvent)
		if !ok {
			return NameUserState{}, ErrInvalidStudioRuleNameState
		}
		state = NameUserState{StudioRuleID: e.StudioRuleID, Used: true}
	}
	return state, nil
}
