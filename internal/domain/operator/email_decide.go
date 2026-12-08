package operator

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// cmd.Email のタグを読んでいなければ、保存のときに Save が ErrUnreadTag を返す（読み忘れで「使われていない」と見えても書けない）
func DecideOperatorEmailRegister(state OperatorEmailState, cmd OperatorEmailRegisterCommand, now time.Time) ([]domain.Event, error) {
	if _, used := state.Users[cmd.Email]; used {
		return nil, ErrOperatorEmailAlreadyRegistered
	}
	event := &OperatorEmailRegisteredEvent{EventMeta: domain.NewEventMeta(now), Email: cmd.Email, OperatorID: cmd.OperatorID}
	return []domain.Event{event}, nil
}
