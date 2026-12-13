package starterset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// state は登録するスターターセットと名前のタグで読んだもの。名前は状態によらずすべてのスターターセットの中で一意
func DecideStarterSetNameRegister(state StarterSetNameState, cmd StarterSetNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidStarterSetNameState
	}
	if state.Used {
		return nil, ErrNameAlreadyRegistered
	}
	event := &StarterSetNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, StarterSetID: cmd.StarterSetID}
	return []domain.Event{event}, nil
}

// スターターセットの状態（準備中・公開中・使用不可）によらず変えられる。名簿に無い（登録していない・削除した）ものは、無いスターターセット。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideStarterSetNameChange(state StarterSetNameState, cmd StarterSetNameChangeCommand, now time.Time) ([]domain.Event, error) {
	if !state.Registered {
		return nil, ErrStarterSetNotFound
	}
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.Used && state.User != cmd.StarterSetID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &StarterSetNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, StarterSetID: cmd.StarterSetID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
