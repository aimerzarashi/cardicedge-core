package gamerule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// プレイヤーの spec のタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveGameRulePlayerSpec(initial GameRuleState, events []domain.RecordedEvent) (GameRuleState, error) {
	return evolve(initial, events, gameRulePlayerSpecTagType, evolveGameRulePlayerSpec)
}

// EvolveGameRulePlayerSpec と同じ形で、対戦の spec のタグを持つイベントだけを当てる
func EvolveGameRuleMatchSpec(initial GameRuleState, events []domain.RecordedEvent) (GameRuleState, error) {
	return evolve(initial, events, gameRuleMatchSpecTagType, evolveGameRuleMatchSpec)
}

func evolve(
	initial GameRuleState, events []domain.RecordedEvent, tagType domain.TagType, apply func(GameRuleState, domain.Event) (GameRuleState, error),
) (GameRuleState, error) {
	state := initial
	versions := initial.GetVersions()
	position := positionOf(initial)
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, tagType) {
			continue
		}
		next, err := apply(state, recorded.Event)
		if err != nil {
			return nil, err
		}
		state = next
		versions = versions.Refresh(recorded.Tags)
		position = recorded.Position
	}
	switch s := state.(type) {
	case UnregisteredGameRule:
		s.Versions = versions
		return s, nil
	case GameRulePlayerSpec:
		s.Versions, s.Position = versions, position
		return s, nil
	case GameRuleMatchSpec:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidGameRuleState
	}
}

func positionOf(state GameRuleState) int64 {
	switch s := state.(type) {
	case GameRulePlayerSpec:
		return s.Position
	case GameRuleMatchSpec:
		return s.Position
	default:
		return 0
	}
}

func evolveGameRulePlayerSpec(state GameRuleState, event domain.Event) (GameRuleState, error) {
	switch e := event.(type) {
	case *GameRuleRegisteredEvent:
		if _, ok := state.(UnregisteredGameRule); !ok {
			return nil, ErrInvalidGameRuleState
		}
		return GameRulePlayerSpec{ID: e.GameRuleID, PublicID: e.PublicID, Spec: e.PlayerSpec}, nil
	case *GameRulePlayerSpecChangedEvent:
		rule, ok := state.(GameRulePlayerSpec)
		if !ok {
			return nil, ErrInvalidGameRuleState
		}
		rule.Spec = e.PlayerSpec
		return rule, nil
	default:
		return nil, ErrInvalidGameRuleState
	}
}

func evolveGameRuleMatchSpec(state GameRuleState, event domain.Event) (GameRuleState, error) {
	switch e := event.(type) {
	case *GameRuleRegisteredEvent:
		if _, ok := state.(UnregisteredGameRule); !ok {
			return nil, ErrInvalidGameRuleState
		}
		return GameRuleMatchSpec{ID: e.GameRuleID, PublicID: e.PublicID, Spec: e.MatchSpec}, nil
	case *GameRuleMatchSpecChangedEvent:
		rule, ok := state.(GameRuleMatchSpec)
		if !ok {
			return nil, ErrInvalidGameRuleState
		}
		rule.Spec = e.MatchSpec
		return rule, nil
	default:
		return nil, ErrInvalidGameRuleState
	}
}
