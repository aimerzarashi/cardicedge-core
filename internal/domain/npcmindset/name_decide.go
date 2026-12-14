package npcmindset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 思考パターンの状態（準備中・公開中・使用不可）によらず変えられる。名前は状態によらずすべての思考パターンの中で一意。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideNPCMindsetRename(
	state NPCMindsetRenameState, cmd NPCMindsetRenameCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != cmd.NPCMindsetID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCMindsetNameChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		PreviousName:        state.Current,
		Name:                cmd.Name,
		NPCMindsetID:        cmd.NPCMindsetID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
