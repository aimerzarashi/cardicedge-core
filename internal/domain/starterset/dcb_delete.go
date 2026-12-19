package starterset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type DeleteCommand struct {
	StarterSetID        ID
	DeletedByOperatorID operator.ID
}

// 削除はすべての面を終えるので、ライフサイクル・名前の持ち主のタグに加えて、3 つの割り当て（性能）のタグも読んで、
// どれかが画面の見た時点より後に変わっていれば断る。割り当てのタグは書かない（削除のイベントは付けない）。
// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.NewSaveCondition）。
// 公開の枠は読まない（消せるのは準備中だけで、公開の枠のタグを持つイベントを出さないため）
func (c DeleteCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.StarterSetID),
		NameOwnerTag(c.StarterSetID),
		UnlockPresetDecksSpecTag(c.StarterSetID),
		UnlockBoardsSpecTag(c.StarterSetID),
		UnlockNPCAvatarsSpecTag(c.StarterSetID),
	}
}

func (c DeleteCommand) ReferenceTags() []domain.Tag {
	return nil
}

// 削除は準備中かを見て、今の名前を手放す
type DeleteState struct {
	Lifecycle Lifecycle
	Name      Name
}

func (c DeleteCommand) Evolve(events []domain.RecordedEvent) (DeleteState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return DeleteState{}, err
	}
	current, nameErr := evolveCurrentName(c.StarterSetID, events)
	return DeleteState{Lifecycle: lifecycle, Name: current}, nameErr
}

// 準備中だけ消せる（公開したものは game に写して配っているため）。名前も手放す
func (c DeleteCommand) Decide(state DeleteState, now time.Time) ([]domain.Event, error) {
	registered, err := requireRegistered(state.Lifecycle)
	if err != nil {
		return nil, err
	}
	if registered.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &DeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		StarterSetID:        c.StarterSetID,
		Name:                state.Name,
		DeletedByOperatorID: c.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
