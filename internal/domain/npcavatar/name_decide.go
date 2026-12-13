package npcavatar

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// state は登録する NPC のアバターと名前のタグで読んだもの。名前は状態によらずすべての NPC のアバターの中で一意
func DecideNPCAvatarNameRegister(state NPCAvatarNameState, cmd NPCAvatarNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidNPCAvatarNameState
	}
	if state.Used {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCAvatarNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, NPCAvatarID: cmd.NPCAvatarID}
	return []domain.Event{event}, nil
}

// NPC のアバターの状態（準備中・公開中・使用不可）によらず変えられる。名簿に無い（登録していない・削除した）ものは、無い NPC のアバター。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideNPCAvatarNameChange(state NPCAvatarNameState, cmd NPCAvatarNameChangeCommand, now time.Time) ([]domain.Event, error) {
	if !state.Registered {
		return nil, ErrNPCAvatarNotFound
	}
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.Used && state.User != cmd.NPCAvatarID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCAvatarNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, NPCAvatarID: cmd.NPCAvatarID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
