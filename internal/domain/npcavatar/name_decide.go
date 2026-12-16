package npcavatar

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// NPC のアバターの状態（準備中・公開中・使用不可）によらず変えられる。名前は状態によらずすべての NPC のアバターの中で一意。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideNPCAvatarRename(
	state NPCAvatarRenameState, cmd NPCAvatarRenameCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != cmd.NPCAvatarID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NPCAvatarNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, NPCAvatarID: cmd.NPCAvatarID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
