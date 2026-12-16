package gamerule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今の値を組み立て、判断に要る値だけを State に写す。
// 複数のタグを 1 回で読むと、ほかのルールのイベントも並ぶので、部品は対象のタグを持つイベントだけを当てる

// name は登録する名前（名前のタグを読むため）
func EvolveGameRuleRegister(gameRuleID ID, name Name, events []domain.RecordedEvent) (GameRuleRegisterState, error) {
	registered, err := evolveRegistered(gameRuleID, events)
	if err != nil {
		return GameRuleRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っているルールは見ない
	_, used, err := evolveNameUser(name, events)
	if err != nil {
		return GameRuleRegisterState{}, err
	}
	return GameRuleRegisterState{Registered: registered, NameUsed: used}, nil
}

func EvolveGameRuleChangePlayerSpec(
	gameRuleID ID, events []domain.RecordedEvent,
) (GameRuleChangePlayerSpecState, error) {
	spec, registered, err := evolvePlayerSpec(gameRuleID, events)
	if err != nil {
		return GameRuleChangePlayerSpecState{}, err
	}
	if !registered {
		return GameRuleChangePlayerSpecState{}, ErrGameRuleNotFound
	}
	return GameRuleChangePlayerSpecState{Spec: spec}, nil
}

func EvolveGameRuleChangeMatchSpec(gameRuleID ID, events []domain.RecordedEvent) (GameRuleChangeMatchSpecState, error) {
	spec, registered, err := evolveMatchSpec(gameRuleID, events)
	if err != nil {
		return GameRuleChangeMatchSpecState{}, err
	}
	if !registered {
		return GameRuleChangeMatchSpecState{}, ErrGameRuleNotFound
	}
	return GameRuleChangeMatchSpecState{Spec: spec}, nil
}

func EvolveGameRuleMatchSpecRead(gameRuleID ID, events []domain.RecordedEvent) (GameRuleMatchSpecReadState, error) {
	spec, registered, err := evolveMatchSpec(gameRuleID, events)
	if err != nil {
		return GameRuleMatchSpecReadState{}, err
	}
	if !registered {
		return GameRuleMatchSpecReadState{}, ErrGameRuleNotFound
	}
	return GameRuleMatchSpecReadState{Spec: spec}, nil
}

// ライフサイクルのタグを持つイベントは、登録のイベントだけ
func evolveRegistered(gameRuleID ID, events []domain.RecordedEvent) (bool, error) {
	registered := false
	tag := GameRuleLifecycleTag(gameRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if _, ok := recorded.Event.(*GameRuleRegisteredEvent); !ok || registered {
			return false, ErrInvalidGameRuleState
		}
		registered = true
	}
	return registered, nil
}

func evolvePlayerSpec(gameRuleID ID, events []domain.RecordedEvent) (PlayerSpec, bool, error) {
	var spec PlayerSpec
	registered := false
	tag := GameRulePlayerSpecTag(gameRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *GameRuleRegisteredEvent:
			if registered {
				return PlayerSpec{}, false, ErrInvalidGameRuleState
			}
			spec, registered = e.PlayerSpec, true
		case *GameRulePlayerSpecChangedEvent:
			if !registered {
				return PlayerSpec{}, false, ErrInvalidGameRuleState
			}
			spec = e.PlayerSpec
		default:
			return PlayerSpec{}, false, ErrInvalidGameRuleState
		}
	}
	return spec, registered, nil
}

func evolveMatchSpec(gameRuleID ID, events []domain.RecordedEvent) (MatchSpec, bool, error) {
	var spec MatchSpec
	registered := false
	tag := GameRuleMatchSpecTag(gameRuleID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *GameRuleRegisteredEvent:
			if registered {
				return MatchSpec{}, false, ErrInvalidGameRuleState
			}
			spec, registered = e.MatchSpec, true
		case *GameRuleMatchSpecChangedEvent:
			if !registered {
				return MatchSpec{}, false, ErrInvalidGameRuleState
			}
			spec = e.MatchSpec
		default:
			return MatchSpec{}, false, ErrInvalidGameRuleState
		}
	}
	return spec, registered, nil
}
