package npcavatar

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type DeleteCommand struct {
	NPCAvatarID         ID
	DeletedByOperatorID operator.ID
}

// 削除はすべての面を終えるので、ライフサイクル・名前の持ち主のタグに加えて、使うデッキ・使う思考パターンのタグも読んで、
// どれかが画面の見た時点より後に変わっていれば断る。使うデッキ・使う思考パターンのタグは書かない（削除のイベントは付けない）。
// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.NewSaveCondition）
func (c DeleteCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.NPCAvatarID), AvailabilityTag(c.NPCAvatarID),
		NameOwnerTag(c.NPCAvatarID),
		DecksSpecTag(c.NPCAvatarID),
		MindsetsSpecTag(c.NPCAvatarID),
	}
}

// 公開と同時なら、どちらか一方だけが通る。画面の revision と比べないのは、公開した事実を「先に変えられた」で隠さないため
func (c DeleteCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag(c.NPCAvatarID)}
}

// 削除は公開したことがあるかを見て、今の名前を手放す
type DeleteState struct {
	Lifecycle Lifecycle
	Published bool
	Name      Name
}

func (c DeleteCommand) Evolve(events []domain.RecordedEvent) (DeleteState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCAvatarID, events)
	if err != nil {
		return DeleteState{}, err
	}
	published, publishedErr := EvolvePublished(c.NPCAvatarID, events)
	if publishedErr != nil {
		return DeleteState{}, publishedErr
	}
	current, nameErr := EvolveCurrentName(c.NPCAvatarID, events)
	return DeleteState{Lifecycle: lifecycle, Published: published, Name: current}, nameErr
}

// 公開したことが無いものだけ消せる（公開したものはスターターセット等から使われうるため）。名前も手放す
func (c DeleteCommand) Decide(state DeleteState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if state.Published {
		return nil, ErrAlreadyPublished
	}
	event := &DeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCAvatarID:         c.NPCAvatarID,
		Name:                state.Name,
		DeletedByOperatorID: c.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
