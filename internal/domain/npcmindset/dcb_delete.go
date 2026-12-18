package npcmindset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type DeleteCommand struct {
	NPCMindsetID        ID
	DeletedByOperatorID operator.ID
}

// 削除はすべての面を終えるので、ライフサイクル・名前の持ち主のタグに加えて、2 つの重みのタグも読んで、どれかが画面の見た時点より後に
// 変わっていれば断る。重みのタグは書かない（削除のイベントは付けない）。今の名前のタグは読む前に分からないが、
// 持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.NewSaveCondition）
func (c DeleteCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.NPCMindsetID),
		NameOwnerTag(c.NPCMindsetID),
		ActionWeightsSpecTag(c.NPCMindsetID),
		CriterionWeightsSpecTag(c.NPCMindsetID),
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
	lifecycle, err := EvolveLifecycle(c.NPCMindsetID, events)
	if err != nil {
		return DeleteState{}, err
	}
	current, nameErr := evolveCurrentName(c.NPCMindsetID, events)
	return DeleteState{Lifecycle: lifecycle, Name: current}, nameErr
}

// 準備中だけ消せる（公開したものは NPC のアバターから使われうるため）。名前も手放す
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
		NPCMindsetID:        c.NPCMindsetID,
		Name:                state.Name,
		DeletedByOperatorID: c.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
