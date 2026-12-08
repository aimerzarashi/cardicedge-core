package operator

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 目的ごとに Decide を分け、コマンドの型を引数で決める（コマンドを interface で受けて振り分けると、違うコマンドを渡す誤りが実行時まで分からないため）。
// 状態は interface で受け、型の確かめは Decide がする（application 層で判定しないため）。
// 中で time.Now を呼ばず発生時刻を受け取るのは、テストで時刻を固定するため。
// []domain.Event で返すのは、application 層がほかのリソースのイベントとまとめて 1 回の Save に渡すため
func DecideOperatorRegister(state OperatorState, cmd OperatorRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredOperator)
	if !ok {
		return nil, ErrInvalidOperatorState
	}
	event := &OperatorRegisteredEvent{EventMeta: domain.NewEventMeta(now), OperatorID: s.ID, PublicID: cmd.PublicID}
	return []domain.Event{event}, nil
}
