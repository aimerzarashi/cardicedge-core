package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、読んだ版を持たせる。渡した状態は書き換えない。
// オペレーターのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveOperator(initial OperatorState, loaded domain.Loaded) (OperatorState, error) {
	state := initial
	for _, event := range loaded.Events {
		if !domain.HasTagOfType(event, operatorTagType) {
			continue
		}
		switch e := event.(type) {
		case *OperatorRegisteredEvent:
			s, ok := state.(UnregisteredOperator)
			if !ok {
				return nil, ErrInvalidOperatorState
			}
			state = Operator{ID: s.ID, PublicID: e.PublicID, Versions: s.Versions}
		default:
			return nil, ErrInvalidOperatorState
		}
	}
	switch s := state.(type) {
	case UnregisteredOperator:
		s.Versions = s.Versions.Refresh(loaded.Versions)
		return s, nil
	case Operator:
		s.Versions = s.Versions.Refresh(loaded.Versions)
		return s, nil
	default:
		return nil, ErrInvalidOperatorState
	}
}
