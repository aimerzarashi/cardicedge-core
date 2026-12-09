package gamerules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版を持たせる。渡した状態は書き換えない。
// ルールのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveGameRules(initial GameRulesState, events []domain.RecordedEvent) (GameRulesState, error) {
	state := initial
	versions := initial.GetVersions()
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, gameRulesTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *GameRulesRegisteredEvent:
			s, ok := state.(UnregisteredGameRules)
			if !ok {
				return nil, ErrInvalidGameRulesState
			}
			state = GameRules{ID: s.ID, PublicID: e.PublicID, Rules: e.Rules, Versions: s.Versions}
		default:
			return nil, ErrInvalidGameRulesState
		}
		versions = versions.Refresh(recorded.Tags)
	}
	switch s := state.(type) {
	case UnregisteredGameRules:
		s.Versions = versions
		return s, nil
	case GameRules:
		s.Versions = versions
		return s, nil
	default:
		return nil, ErrInvalidGameRulesState
	}
}
