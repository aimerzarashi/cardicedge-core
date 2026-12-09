package studiorules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版を持たせる。渡した状態は書き換えない。
// ルールのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveStudioRules(initial StudioRulesState, events []domain.RecordedEvent) (StudioRulesState, error) {
	state := initial
	versions := initial.GetVersions()
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, studioRulesTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *StudioRulesRegisteredEvent:
			s, ok := state.(UnregisteredStudioRules)
			if !ok {
				return nil, ErrInvalidStudioRulesState
			}
			state = StudioRules{ID: s.ID, PublicID: e.PublicID, Rules: e.Rules, Versions: s.Versions}
		default:
			return nil, ErrInvalidStudioRulesState
		}
		versions = versions.Refresh(recorded.Tags)
	}
	switch s := state.(type) {
	case UnregisteredStudioRules:
		s.Versions = versions
		return s, nil
	case StudioRules:
		s.Versions = versions
		return s, nil
	default:
		return nil, ErrInvalidStudioRulesState
	}
}
