package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type RenameCommand struct {
	CardID              ID
	Name                Name
	ChangedByOperatorID operator.ID
}

// 変える前の名前のタグも書くが、読む前には値が分からないので並べない。その版は、名前の持ち主のタグで読んだ名前のイベントに
// 付いているので、流れが読んだイベントから拾う（domain.NewSaveCondition）
func (c RenameCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), NameOwnerTag(c.CardID)}
}

// 新しい名前のタグには、ほかのカードのイベントも載るので、revision と比べない
func (c RenameCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RenameState struct {
	Lifecycle Lifecycle
	// 変えるカードの今の名前
	Current Name
	// 新しい名前を今使っているカード。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}

func (c RenameCommand) Evolve(events []domain.RecordedEvent) (RenameState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return RenameState{}, err
	}
	roster, rosterErr := evolveNameRoster(c.CardID, c.Name, events)
	if rosterErr != nil {
		return RenameState{}, rosterErr
	}
	return RenameState{Lifecycle: lifecycle, Current: roster.current, NameUser: roster.user, NameUsed: roster.used}, nil
}

// カードの状態（準備中・公開中・使用不可）によらず変えられる。名簿は種類をまたいで 1 つなので、クリーチャーが使う名前はアイテム・スペルにも使えない。
// 比べ方をそろえると同じでも書き方が違えば変える（全角を半角に直す等）。そのとき使っているのは自分なので、重なりにしない
func (c RenameCommand) Decide(state RenameState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if state.Current == c.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != c.CardID {
		return nil, ErrCardNameAlreadyRegistered
	}
	event := &NameChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		PreviousName:        state.Current,
		Name:                c.Name,
		CardID:              c.CardID,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
