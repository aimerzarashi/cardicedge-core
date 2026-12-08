package studiorules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、読んだ版を持たせる。渡した状態は書き換えない。
// ルールのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveStudioRules(initial StudioRulesState, loaded domain.Loaded) (StudioRulesState, error) {
	state := initial
	for _, event := range loaded.Events {
		if !domain.HasTagOfType(event, studioRulesTagType) {
			continue
		}
		switch e := event.(type) {
		case *StudioRulesRegisteredEvent:
			s, ok := state.(UnregisteredStudioRules)
			if !ok {
				return nil, ErrInvalidStudioRulesState
			}
			state = StudioRules{ID: s.ID, PublicID: e.PublicID, Rules: e.Rules, Versions: s.Versions}
		default:
			return nil, ErrInvalidStudioRulesState
		}
	}
	switch s := state.(type) {
	case UnregisteredStudioRules:
		s.Versions = s.Versions.Refresh(loaded.Versions)
		return s, nil
	case StudioRules:
		s.Versions = s.Versions.Refresh(loaded.Versions)
		return s, nil
	default:
		return nil, ErrInvalidStudioRulesState
	}
}
