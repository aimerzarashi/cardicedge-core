package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// カードの状態（準備中・公開中・使用不可）によらず変えられる。名簿は種類をまたいで 1 つなので、クリーチャーが使う名前はアイテム・スペルにも使えない。
// 比べ方をそろえると同じでも書き方が違えば変える（全角を半角に直す等）。そのとき使っているのは自分なので、重なりにしない
func DecideCardRename(
	state CardRenameState, cmd CardRenameCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != cmd.CardID {
		return nil, ErrCardNameAlreadyRegistered
	}
	event := &CardNameChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		PreviousName:        state.Current,
		Name:                cmd.Name,
		CardID:              cmd.CardID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
