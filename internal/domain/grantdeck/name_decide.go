package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// state は登録する配布デッキと名前のタグで読んだもの。名前は状態によらずすべての配布デッキの中で一意
func DecideGrantDeckNameRegister(state GrantDeckNameState, cmd GrantDeckNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidGrantDeckNameState
	}
	if state.Used {
		return nil, ErrNameAlreadyRegistered
	}
	event := &GrantDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, GrantDeckID: cmd.GrantDeckID}
	return []domain.Event{event}, nil
}

// 配布デッキの状態（準備中・公開中・使用不可）によらず変えられる。名簿に無い（登録していない・削除した）ものは、無い配布デッキ。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideGrantDeckNameChange(state GrantDeckNameState, cmd GrantDeckNameChangeCommand, now time.Time) ([]domain.Event, error) {
	if !state.Registered {
		return nil, ErrGrantDeckNotFound
	}
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.Used && state.User != cmd.GrantDeckID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &GrantDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, GrantDeckID: cmd.GrantDeckID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
