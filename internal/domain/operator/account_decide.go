package operator

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 紐づけのイベントは 2 つの名簿のタグを持つ。アドレスが 1 回だけ紐づけられることは、メールアドレスの名簿の版で守る
func DecideOperatorAccountLink(state OperatorAccountState, cmd OperatorAccountLinkCommand, now time.Time) ([]domain.Event, error) {
	if _, linked := state.LinkedOperator(cmd.Account); linked {
		return nil, ErrOperatorAccountAlreadyLinked
	}
	operatorID, registered := cmd.EmailState.Users[cmd.Email]
	if !registered {
		return nil, ErrOperatorEmailNotRegistered
	}
	if cmd.EmailState.Linked[cmd.Email] {
		return nil, ErrOperatorEmailAlreadyLinked
	}
	event := &OperatorAccountLinkedEvent{
		EventMeta:  domain.NewEventMeta(now),
		Email:      cmd.Email,
		Issuer:     cmd.Account.Issuer,
		Subject:    cmd.Account.Subject,
		OperatorID: operatorID,
	}
	return []domain.Event{event}, nil
}
