package gamerules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、読んだ版を持たせる。渡した状態は書き換えない。
// ルールのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveGameRules(initial GameRulesState, loaded domain.Loaded) (GameRulesState, error) {
	state := initial
	for _, event := range loaded.Events {
		if !domain.HasTagOfType(event, gameRulesTagType) {
			continue
		}
		switch e := event.(type) {
		case *GameRulesRegisteredEvent:
			s, ok := state.(UnregisteredGameRules)
			if !ok {
				return nil, ErrInvalidGameRulesState
			}
			state = GameRules{ID: s.ID, PublicID: e.PublicID, Rules: e.Rules, Versions: s.Versions}
		default:
			return nil, ErrInvalidGameRulesState
		}
	}
	switch s := state.(type) {
	case UnregisteredGameRules:
		s.Versions = s.Versions.Refresh(loaded.Versions)
		return s, nil
	case GameRules:
		s.Versions = s.Versions.Refresh(loaded.Versions)
		return s, nil
	default:
		return nil, ErrInvalidGameRulesState
	}
}
