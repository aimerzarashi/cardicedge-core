package operator

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 目的ごとに Decide を分け、コマンドの型を引数で決める（コマンドを interface で受けて振り分けると、違うコマンドを渡す誤りが実行時まで分からないため）。
// 中で time.Now を呼ばず発生時刻を受け取るのは、テストで時刻を固定するため。
// オペレーターの登録と名簿への登録は 1 つの事実なので、1 つの Decide が 2 つのイベントを返す
func DecideOperatorRegister(
	state OperatorRegisterState, cmd OperatorRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidOperatorState
	}
	if state.EmailUsed {
		return nil, ErrOperatorEmailAlreadyRegistered
	}
	return []domain.Event{
		&OperatorRegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			OperatorID: cmd.OperatorID,
			PublicID:   cmd.PublicID,
		},
		&OperatorEmailRegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			Email:      cmd.Email,
			OperatorID: cmd.OperatorID,
		},
	}, nil
}
