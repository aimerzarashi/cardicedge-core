package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前の変更の境界。書くタグは、カードの名前の持ち主のタグと新しい名前のタグ。変える前の名前のタグも書くが、読む前には値が分からない。
// その版は、カードがその名前を得たイベントのタグに付いているので、境界が読んだイベントから集める（domain.WriteVersions）。
// 比べる位置は、このカードの名前のイベントだけ（新しい名前のタグには、ほかのカードのイベントも載るため）
func CardRenameBoundary(cardID ID, name Name) domain.Boundary[CardRenameState] {
	owner := CardNameOwnerTag(cardID)
	return domain.NewBoundary(
		[]domain.Tag{owner, CardNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (CardRenameState, error) {
			return EvolveCardRename(cardID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf([]domain.Tag{owner}, events)
	})
}

type CardRenameCommand struct {
	CardID              ID
	Name                Name
	ChangedByOperatorID operator.ID
}

// 名前の変更の State。版・位置は持たない（変える前の名前のタグの版は、境界がカードの名前のイベントのタグから集める。core#228）
type CardRenameState struct {
	// 変えるカードの今の名前
	Current Name
	// 新しい名前を今使っているカード。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}

// 名簿に無いカードは、無いカード
func EvolveCardRename(cardID ID, name Name, events []domain.RecordedEvent) (CardRenameState, error) {
	roster, err := evolveNameRoster(cardID, name, events)
	if err != nil {
		return CardRenameState{}, err
	}
	if !roster.registered {
		return CardRenameState{}, ErrCardNotFound
	}
	return CardRenameState{Current: roster.current, NameUser: roster.user, NameUsed: roster.used}, nil
}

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
