package board

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// ボードの状態（準備中・公開中・使用不可）によらず変えられる。名前は状態によらずすべてのボードの中で一意。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideBoardRename(state BoardRenameState, cmd BoardRenameCommand, now time.Time) ([]domain.Event, error) {
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != cmd.BoardID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &BoardNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, BoardID: cmd.BoardID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
