package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 読んだイベントのうち、そのアカウントのタグを持つものだけを当てる（境界は複数のタグを 1 回で読むため）
func EvolveOperatorAccount(account Account, events []domain.RecordedEvent) (OperatorAccountState, error) {
	tag := OperatorAccountTag(account)
	var state OperatorAccountState
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *OperatorAccountLinkedEvent:
			// 名簿の判定を通らずに同じアカウントが 2 人目に紐づくのは、壊れた記録
			if state.Linked {
				return OperatorAccountState{}, ErrInvalidOperatorAccountState
			}
			state = OperatorAccountState{Operator: e.OperatorID, Linked: true}
		default:
			return OperatorAccountState{}, ErrInvalidOperatorAccountState
		}
	}
	return state, nil
}

func EvolveOperatorAccountLink(
	account Account, email Email, events []domain.RecordedEvent,
) (OperatorAccountLinkState, error) {
	accountState, err := EvolveOperatorAccount(account, events)
	if err != nil {
		return OperatorAccountLinkState{}, err
	}
	roster, err := evolveEmailRoster(email, events)
	if err != nil {
		return OperatorAccountLinkState{}, err
	}
	return OperatorAccountLinkState{
		Account:         accountState,
		EmailUser:       roster.user,
		EmailRegistered: roster.registered,
		EmailLinked:     roster.linked,
	}, nil
}
