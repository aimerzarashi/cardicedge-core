package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らない理由と、読んだ値を受け取る理由は、メールアドレスの名簿と同じ
func EvolveOperatorAccount(account Account, events []domain.RecordedEvent) (OperatorAccountState, error) {
	state := OperatorAccountState{Operators: map[Account]ID{}, Versions: domain.NewVersions(OperatorAccountTag(account))}
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, operatorAccountTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *OperatorAccountLinkedEvent:
			// 名簿の判定を通らずに同じアカウントが 2 人目に紐づくのは、壊れた記録
			if _, linked := state.Operators[e.Account()]; linked {
				return OperatorAccountState{}, ErrInvalidOperatorAccountState
			}
			state.Operators[e.Account()] = e.OperatorID
		default:
			return OperatorAccountState{}, ErrInvalidOperatorAccountState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	return state, nil
}
