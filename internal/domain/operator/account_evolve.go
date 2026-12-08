package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、メールアドレスの名簿と同じ理由
func EvolveOperatorAccount(loaded domain.Loaded) (OperatorAccountState, error) {
	state := OperatorAccountState{Operators: map[Account]ID{}, Versions: domain.NewVersions()}
	for tag, version := range loaded.Versions {
		if tag.Type == operatorAccountTagType {
			state.Versions[tag] = version
		}
	}
	for _, event := range loaded.Events {
		if !domain.HasTagOfType(event, operatorAccountTagType) {
			continue
		}
		switch e := event.(type) {
		case *OperatorAccountLinkedEvent:
			// 名簿の判定を通らずに同じアカウントが 2 人目に紐づくのは、壊れた記録
			if _, linked := state.Operators[e.Account()]; linked {
				return OperatorAccountState{}, ErrInvalidOperatorAccountState
			}
			state.Operators[e.Account()] = e.OperatorID
		default:
			return OperatorAccountState{}, ErrInvalidOperatorAccountState
		}
	}
	return state, nil
}
