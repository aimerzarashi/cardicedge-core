package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 配布デッキの状態（準備中・公開中・使用不可）によらず変えられる。名前は状態によらずすべての配布デッキの中で一意。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideGrantDeckRename(
	state GrantDeckRenameState, cmd GrantDeckRenameCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != cmd.GrantDeckID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &GrantDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, GrantDeckID: cmd.GrantDeckID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
