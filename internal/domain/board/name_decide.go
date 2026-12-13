package board

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// state は登録するボードと名前のタグで読んだもの。名前は状態によらずすべてのボードの中で一意
func DecideBoardNameRegister(state BoardNameState, cmd BoardNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidBoardNameState
	}
	if state.Used {
		return nil, ErrNameAlreadyRegistered
	}
	event := &BoardNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, BoardID: cmd.BoardID}
	return []domain.Event{event}, nil
}

// ボードの状態（準備中・公開中・使用不可）によらず変えられる。名簿に無い（登録していない・削除した）ものは、無いボード。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideBoardNameChange(state BoardNameState, cmd BoardNameChangeCommand, now time.Time) ([]domain.Event, error) {
	if !state.Registered {
		return nil, ErrBoardNotFound
	}
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.Used && state.User != cmd.BoardID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &BoardNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, BoardID: cmd.BoardID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
