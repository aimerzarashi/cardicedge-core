package npcmindset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開した時点の姿（Snapshot）を出す。中身が前と同じでも出す（公開は何度もする操作で、変わったかはここで見ない。core#231）
type PublishCommand struct {
	NPCMindsetID          ID
	PublishedByOperatorID operator.ID
}

// 公開する中身のタグは、画面が見た後に変わっていれば断る。公開のタグを revision と比べないのは、公開しただけで画面を古くしないため
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.NPCMindsetID),
		AvailabilityTag(c.NPCMindsetID),
		NameOwnerTag(c.NPCMindsetID),
		ActionWeightsSpecTag(c.NPCMindsetID),
		CriterionWeightsSpecTag(c.NPCMindsetID),
	}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag(c.NPCMindsetID)}
}

type PublishState struct {
	Lifecycle        Lifecycle
	Availability     master.Availability
	Name             Name
	ActionWeights    ActionWeights
	CriterionWeights CriterionWeights
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCMindsetID, events)
	if err != nil {
		return PublishState{}, err
	}
	availability, availabilityErr := EvolveAvailability(c.NPCMindsetID, events)
	if availabilityErr != nil {
		return PublishState{}, availabilityErr
	}
	name, nameErr := EvolveCurrentName(c.NPCMindsetID, events)
	if nameErr != nil {
		return PublishState{}, nameErr
	}
	actionWeights, actionErr := evolveActionWeights(c.NPCMindsetID, events)
	if actionErr != nil {
		return PublishState{}, actionErr
	}
	criterionWeights, criterionErr := evolveCriterionWeights(c.NPCMindsetID, events)
	return PublishState{
		Lifecycle: lifecycle, Availability: availability, Name: name,
		ActionWeights: actionWeights, CriterionWeights: criterionWeights,
	}, criterionErr
}

// 公開に満たす条件は無い（重みはどの値でも NPC が選べる）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		NPCMindsetID:          c.NPCMindsetID,
		Name:                  state.Name,
		Availability:          state.Availability,
		ActionWeights:         state.ActionWeights,
		CriterionWeights:      state.CriterionWeights,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
