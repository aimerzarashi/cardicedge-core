package npcmindset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// state は登録する思考パターンと名前のタグで読んだもの。名前は状態によらずすべての思考パターンの中で一意
func DecideNPCMindsetNameRegister(state NPCMindsetNameState, cmd NPCMindsetNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidNPCMindsetNameState
	}
	if state.Used {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCMindsetNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, NPCMindsetID: cmd.NPCMindsetID}
	return []domain.Event{event}, nil
}

// 思考パターンの状態（準備中・公開中・使用不可）によらず変えられる。名簿に無い（登録していない・削除した）ものは、無い思考パターン。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideNPCMindsetNameChange(state NPCMindsetNameState, cmd NPCMindsetNameChangeCommand, now time.Time) ([]domain.Event, error) {
	if !state.Registered {
		return nil, ErrNPCMindsetNotFound
	}
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.Used && state.User != cmd.NPCMindsetID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCMindsetNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, NPCMindsetID: cmd.NPCMindsetID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
