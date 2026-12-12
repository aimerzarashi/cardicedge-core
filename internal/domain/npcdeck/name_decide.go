package npcdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// state は登録するNPC のデッキと名前のタグで読んだもの。名前は状態によらずすべてのNPC のデッキの中で一意
func DecideNPCDeckNameRegister(state NPCDeckNameState, cmd NPCDeckNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidNPCDeckNameState
	}
	if state.Used {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, NPCDeckID: cmd.NPCDeckID}
	return []domain.Event{event}, nil
}

// NPC のデッキの状態（準備中・公開中・使用不可）によらず変えられる。名簿に無い（登録していない・削除した）ものは、無いNPC のデッキ。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideNPCDeckNameChange(state NPCDeckNameState, cmd NPCDeckNameChangeCommand, now time.Time) ([]domain.Event, error) {
	if !state.Registered {
		return nil, ErrNPCDeckNotFound
	}
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.Used && state.User != cmd.NPCDeckID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, NPCDeckID: cmd.NPCDeckID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
