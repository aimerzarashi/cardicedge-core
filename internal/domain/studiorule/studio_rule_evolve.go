package studiorule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// ボードの spec のタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveStudioRuleBoardSpec(initial StudioRuleState, events []domain.RecordedEvent) (StudioRuleState, error) {
	state := initial
	versions := initial.GetVersions()
	var position int64
	if s, ok := initial.(StudioRuleBoardSpec); ok {
		position = s.Position
	}
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, studioRuleBoardSpecTagType) {
			continue
		}
		next, err := evolveStudioRuleBoardSpec(state, recorded.Event)
		if err != nil {
			return nil, err
		}
		state = next
		versions = versions.Refresh(recorded.Tags)
		position = recorded.Position
	}
	switch s := state.(type) {
	case UnregisteredStudioRule:
		s.Versions = versions
		return s, nil
	case StudioRuleBoardSpec:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidStudioRuleState
	}
}

func evolveStudioRuleBoardSpec(state StudioRuleState, event domain.Event) (StudioRuleState, error) {
	switch e := event.(type) {
	case *StudioRuleRegisteredEvent:
		if _, ok := state.(UnregisteredStudioRule); !ok {
			return nil, ErrInvalidStudioRuleState
		}
		return StudioRuleBoardSpec{ID: e.StudioRuleID, PublicID: e.PublicID, Spec: e.BoardSpec}, nil
	case *StudioRuleBoardSpecChangedEvent:
		rule, ok := state.(StudioRuleBoardSpec)
		if !ok {
			return nil, ErrInvalidStudioRuleState
		}
		rule.Spec = e.BoardSpec
		return rule, nil
	default:
		return nil, ErrInvalidStudioRuleState
	}
}
