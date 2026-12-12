package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 種類をまたいで 1 つの名簿なので、クリーチャーが使う名前はアイテム・スペルにも使えない。
// state は登録するカードと名前のタグで読んだもの
func DecideCardNameRegister(state CardNameState, cmd CardNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidCardNameState
	}
	if state.Used {
		return nil, ErrCardNameAlreadyRegistered
	}
	event := &CardNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, CardID: cmd.CardID}
	return []domain.Event{event}, nil
}

// カードの状態（準備中・公開中・使用不可）によらず変えられる。名簿に無いカードは、無いカード。state は変えるカードと新しい名前のタグで読んだもの。
// 比べ方をそろえると同じでも書き方が違えば変える（全角を半角に直す等）。そのとき使っているのは自分なので、重なりにしない
func DecideCardNameChange(state CardNameState, cmd CardNameChangeCommand, now time.Time) ([]domain.Event, error) {
	if !state.Registered {
		return nil, ErrCardNotFound
	}
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.Used && state.User != cmd.CardID {
		return nil, ErrCardNameAlreadyRegistered
	}
	event := &CardNameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, CardID: cmd.CardID, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
