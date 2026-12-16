package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 名前を変える境界（card.RenameBoundary と同じ形）。書くタグは配布デッキの持ち主のタグと新しい名前のタグ。
// 前の名前のタグは読む前に分からないが、持ち主のタグで読んだイベントに付いた版から書く。
// 画面の revision と比べるのは、この配布デッキの名前のイベントだけ（新しい名前のタグには、ほかの配布デッキのイベントも並ぶため）
func RenameBoundary(grantDeckID ID, name Name) domain.Boundary[RenameState] {
	owner := []domain.Tag{NameOwnerTag(grantDeckID)}
	return domain.NewBoundary(
		[]domain.Tag{owner[0], NameTag(name)}, nil,
		func(events []domain.RecordedEvent) (RenameState, error) {
			return EvolveRename(grantDeckID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(owner, events)
	})
}

type RenameCommand struct {
	GrantDeckID         ID
	Name                Name
	ChangedByOperatorID operator.ID
}

// 名前を変える State（card.RenameState と同じ形）
type RenameState struct {
	Current Name
	// 新しい名前を今使っている配布デッキ。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}

// 名簿に無い（登録していない・削除した）配布デッキは、無い配布デッキ
func EvolveRename(grantDeckID ID, name Name, events []domain.RecordedEvent) (RenameState, error) {
	current, registered, err := evolveCurrentName(grantDeckID, events)
	if err != nil {
		return RenameState{}, err
	}
	if !registered {
		return RenameState{}, ErrGrantDeckNotFound
	}
	user, used, err := evolveNameUse(name, events)
	if err != nil {
		return RenameState{}, err
	}
	return RenameState{Current: current, NameUser: user, NameUsed: used}, nil
}

// 配布デッキの状態（準備中・公開中・使用不可）によらず変えられる。名前は状態によらずすべての配布デッキの中で一意。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func DecideRename(
	state RenameState, cmd RenameCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Current == cmd.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != cmd.GrantDeckID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NameChangedEvent{
		EventMeta: domain.NewEventMeta(now), PreviousName: state.Current, Name: cmd.Name, GrantDeckID: cmd.GrantDeckID,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
