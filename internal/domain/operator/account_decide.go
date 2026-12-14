package operator

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 紐づけのイベントは 2 つの名簿のタグを持つ。アドレスが 1 回だけ紐づけられることは、メールアドレスの名簿の版で守る
func DecideOperatorAccountLink(
	state OperatorAccountLinkState, cmd OperatorAccountLinkCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Account.Linked {
		return nil, ErrOperatorAccountAlreadyLinked
	}
	if !state.EmailRegistered {
		return nil, ErrOperatorEmailNotRegistered
	}
	if state.EmailLinked {
		return nil, ErrOperatorEmailAlreadyLinked
	}
	event := &OperatorAccountLinkedEvent{
		EventMeta:  domain.NewEventMeta(now),
		Email:      cmd.Email,
		Issuer:     cmd.Account.Issuer,
		Subject:    cmd.Account.Subject,
		OperatorID: state.EmailUser,
	}
	return []domain.Event{event}, nil
}
