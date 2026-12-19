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
func (c DeleteCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.StarterSetID),
		AvailabilityTag(c.StarterSetID),
		NameOwnerTag(c.StarterSetID),
		UnlockPresetDecksSpecTag(c.StarterSetID),
		UnlockBoardsSpecTag(c.StarterSetID),
		UnlockNPCAvatarsSpecTag(c.StarterSetID),
	}
}

// 公開と同時なら、どちらか一方だけが通る。画面の revision と比べないのは、公開した事実を「先に変えられた」で隠さないため
func (c DeleteCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag(c.StarterSetID)}
}

// 削除は公開したことがあるかを見て、今の名前を手放す
type DeleteState struct {
	Lifecycle Lifecycle
	Published bool
	Name      Name
}

func (c DeleteCommand) Evolve(events []domain.RecordedEvent) (DeleteState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return DeleteState{}, err
	}
	published, publishedErr := EvolvePublished(c.StarterSetID, events)
	if publishedErr != nil {
		return DeleteState{}, publishedErr
	}
	current, nameErr := EvolveCurrentName(c.StarterSetID, events)
	return DeleteState{Lifecycle: lifecycle, Published: published, Name: current}, nameErr
}

// 公開したことが無いものだけ消せる（公開したものは game に写して配っているため）。名前も手放す
func (c DeleteCommand) Decide(state DeleteState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if state.Published {
		return nil, ErrAlreadyPublished
	}
	event := &DeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		StarterSetID:        c.StarterSetID,
		Name:                state.Name,
		DeletedByOperatorID: c.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
