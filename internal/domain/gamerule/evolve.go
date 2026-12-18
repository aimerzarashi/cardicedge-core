package gamerule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 部品は対象のタグを持つイベントだけを当てる（複数のタグを 1 回で読むと、ほかのルールのイベントも並ぶため）。
// Evolve は事実を当てるだけで、並びは確かめない（防ぐのは Decide）。知らない種類のイベントだけを誤りにする

// ライフサイクルのタグを持つイベントは、登録のイベントだけ
func EvolveLifecycle(gameRuleID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(gameRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if _, ok := recorded.Event.(*RegisteredEvent); !ok {
			return nil, ErrInvalidGameRuleState
		}
		lifecycle = Registered{}
	}
	return lifecycle, nil
}

func evolvePlayerSpec(gameRuleID ID, events []domain.RecordedEvent) (PlayerSpec, error) {
	var spec PlayerSpec
	tag := PlayerSpecTag(gameRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			spec = e.PlayerSpec
		case *PlayerSpecChangedEvent:
			spec = e.PlayerSpec
		default:
			return PlayerSpec{}, ErrInvalidGameRuleState
		}
	}
	return spec, nil
}

// ほかのコマンドに渡すために対戦の spec を読む（GameRuleHandler.GetDefault）ので公開する
func EvolveMatchSpec(gameRuleID ID, events []domain.RecordedEvent) (MatchSpec, error) {
	var spec MatchSpec
	tag := MatchSpecTag(gameRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			spec = e.MatchSpec
		case *MatchSpecChangedEvent:
			spec = e.MatchSpec
		default:
			return MatchSpec{}, ErrInvalidGameRuleState
		}
	}
	return spec, nil
}

// 名前から使っているルールを引く（登録の判断と、GameRuleHandler.GetDefault が使う）。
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
			return NameUserState{}, ErrInvalidGameRuleNameState
		}
		state = NameUserState{GameRuleID: e.GameRuleID, Used: true}
	}
	return state, nil
}
