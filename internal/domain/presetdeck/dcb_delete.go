package presetdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type DeleteCommand struct {
	PresetDeckID        ID
	DeletedByOperatorID operator.ID
}

// 削除はすべての面を終えるので、ライフサイクル・名前の持ち主のタグに加えて、性能のタグも読んで、どれかが画面の見た時点より後に
// 変わっていれば断る。性能のタグは書かない（削除のイベントは付けない）。今の名前のタグは読む前に分からないが、
// 持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.NewSaveCondition）
func (c DeleteCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.PresetDeckID),
		AvailabilityTag(c.PresetDeckID),
		NameOwnerTag(c.PresetDeckID),
		SpecTag(c.PresetDeckID),
	}
}

// 公開と同時なら、どちらか一方だけが通る。画面の revision と比べないのは、公開した事実を「先に変えられた」で隠さないため
func (c DeleteCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag(c.PresetDeckID)}
}

// 削除は公開したことがあるかを見て、今の名前を手放す
type DeleteState struct {
	Lifecycle Lifecycle
	Published bool
	Name      Name
}

func (c DeleteCommand) Evolve(events []domain.RecordedEvent) (DeleteState, error) {
	lifecycle, err := EvolveLifecycle(c.PresetDeckID, events)
	if err != nil {
		return DeleteState{}, err
	}
	published, publishedErr := EvolvePublished(c.PresetDeckID, events)
	if publishedErr != nil {
		return DeleteState{}, publishedErr
	}
	current, nameErr := EvolveCurrentName(c.PresetDeckID, events)
	return DeleteState{Lifecycle: lifecycle, Published: published, Name: current}, nameErr
}

// 公開したことが無いものだけ消せる（公開したものはスターターセットから使われうるため）。名前も手放す
func (c DeleteCommand) Decide(state DeleteState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if state.Published {
		return nil, ErrAlreadyPublished
	}
	event := &DeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		PresetDeckID:        c.PresetDeckID,
		Name:                state.Name,
		DeletedByOperatorID: c.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
