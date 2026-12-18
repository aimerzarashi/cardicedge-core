package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 部品は対象のタグを持つイベントだけを当てる（複数のタグを 1 回で読むと、ほかのオペレーターのイベントも並ぶため）。
// Evolve は事実を当てるだけで、並びは確かめない（防ぐのは Decide）。知らない種類のイベントだけを誤りにする

// ライフサイクルのタグを持つイベントは、登録のイベントだけ
func EvolveLifecycle(operatorID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(operatorID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if _, ok := recorded.Event.(*RegisteredEvent); !ok {
			return nil, ErrInvalidOperatorState
		}
		lifecycle = Registered{}
	}
	return lifecycle, nil
}

// ログインの速い道（OperatorHandler.Authenticate の ①）が、アカウントのタグだけを読んで使うので公開する
func EvolveAccount(account Account, events []domain.RecordedEvent) (AccountState, error) {
	var state AccountState
	tag := AccountTag(account)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		e, ok := recorded.Event.(*AccountLinkedEvent)
		if !ok {
			return AccountState{}, ErrInvalidOperatorAccountState
		}
		state = AccountState{Operator: e.OperatorID, Linked: true}
	}
	return state, nil
}

func evolveEmailRoster(email Email, events []domain.RecordedEvent) (emailRoster, error) {
	var roster emailRoster
	tag := EmailTag(email)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *EmailRegisteredEvent:
			roster = emailRoster{user: e.OperatorID, registered: true}
		case *AccountLinkedEvent:
			roster.linked = true
		default:
			return emailRoster{}, ErrInvalidOperatorEmailState
		}
	}
	return roster, nil
}
