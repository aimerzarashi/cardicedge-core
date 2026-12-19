package presetdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type RenameCommand struct {
	PresetDeckID        ID
	Name                Name
	ChangedByOperatorID operator.ID
}

// 変える前の名前のタグも書くが、読む前には値が分からないので並べない。その版は、名前の持ち主のタグで読んだ名前のイベントに
// 付いているので、流れが読んだイベントから拾う（domain.NewSaveCondition）
func (c RenameCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.PresetDeckID), NameOwnerTag(c.PresetDeckID)}
}

// 新しい名前のタグには、ほかのプリセットデッキのイベントも載るので、revision と比べない
func (c RenameCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RenameState struct {
	Lifecycle Lifecycle
	// 変えるプリセットデッキの今の名前
	Current Name
	// 新しい名前を今使っているプリセットデッキ。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}

func (c RenameCommand) Evolve(events []domain.RecordedEvent) (RenameState, error) {
	lifecycle, err := EvolveLifecycle(c.PresetDeckID, events)
	if err != nil {
		return RenameState{}, err
	}
	current, currentErr := evolveCurrentName(c.PresetDeckID, events)
	if currentErr != nil {
		return RenameState{}, currentErr
	}
	user, used, useErr := evolveNameUse(c.Name, events)
	return RenameState{Lifecycle: lifecycle, Current: current, NameUser: user, NameUsed: used}, useErr
}

// プリセットデッキの状態（準備中・公開中・使用不可）によらず変えられる。名前は状態によらずすべてのプリセットデッキの中で一意。
// 比べ方をそろえると同じでも書き方が違えば変える。そのとき使っているのは自分なので、重なりにしない
func (c RenameCommand) Decide(state RenameState, now time.Time) ([]domain.Event, error) {
	if _, err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if state.Current == c.Name {
		return nil, nil
	}
	if state.NameUsed && state.NameUser != c.PresetDeckID {
		return nil, ErrNameAlreadyRegistered
	}
	event := &NameChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		PreviousName:        state.Current,
		Name:                c.Name,
		PresetDeckID:        c.PresetDeckID,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
