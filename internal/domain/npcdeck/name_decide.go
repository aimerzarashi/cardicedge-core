package npcdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// NPC のデッキの状態（準備中・公開中・使用不可）によらず変えられる。名前は状態によらずすべての NPC のデッキの中で一意。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideNPCDeckRename(state NPCDeckRenameState, cmd NPCDeckRenameCommand, now time.Time) ([]domain.Event, error) {
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != cmd.NPCDeckID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, NPCDeckID: cmd.NPCDeckID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
