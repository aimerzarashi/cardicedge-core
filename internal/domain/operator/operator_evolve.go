package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版を持たせる。渡した状態は書き換えない。
// オペレーターのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveOperator(initial OperatorState, events []domain.RecordedEvent) (OperatorState, error) {
	state := initial
	versions := initial.GetVersions()
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, operatorLifecycleTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *OperatorRegisteredEvent:
			s, ok := state.(UnregisteredOperator)
			if !ok {
				return nil, ErrInvalidOperatorState
			}
			state = Operator{ID: s.ID, PublicID: e.PublicID}
		default:
			return nil, ErrInvalidOperatorState
		}
		versions = versions.Refresh(recorded.Tags)
	}
	switch s := state.(type) {
	case UnregisteredOperator:
		s.Versions = versions
		return s, nil
	case Operator:
		s.Versions = versions
		return s, nil
	default:
		return nil, ErrInvalidOperatorState
	}
}
