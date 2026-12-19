package npcavatar

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開した時点の姿（Snapshot）を出す。中身が前と同じでも出す（公開は何度もする操作で、変わったかはここで見ない。core#231）
// 参照先のタグは読む前に要るので、割り当ての ID は呼ぶ側が先に読んで入れる（読んだ後に割り当てが変わっていれば Decide が断る）
type PublishCommand struct {
	NPCAvatarID ID
	// 割り当てた順
	NPCDeckIDs            []npcdeck.ID
	NPCMindsetIDs         []npcmindset.ID
	PublishedByOperatorID operator.ID
}

// 公開する中身のタグは、画面が見た後に変わっていれば断る。公開のタグを revision と比べないのは、公開しただけで画面を古くしないため
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.NPCAvatarID),
		AvailabilityTag(c.NPCAvatarID),
		NameOwnerTag(c.NPCAvatarID),
		DecksSpecTag(c.NPCAvatarID),
		MindsetsSpecTag(c.NPCAvatarID),
	}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	tags := []domain.Tag{PublicationTag(c.NPCAvatarID)}
	for _, npcDeckID := range c.NPCDeckIDs {
		tags = append(tags, npcdeck.PublishReferenceTags(npcDeckID)...)
	}
	for _, npcMindsetID := range c.NPCMindsetIDs {
		tags = append(tags, npcmindset.PublishReferenceTags(npcMindsetID)...)
	}
	return tags
}

type PublishState struct {
	Lifecycle            Lifecycle
	Availability         master.Availability
	Name                 Name
	NPCDeckIDs           []npcdeck.ID
	NPCMindsetIDs        []npcmindset.ID
	NPCDeckReferences    map[npcdeck.ID]master.PublishReference
	NPCMindsetReferences map[npcmindset.ID]master.PublishReference
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCAvatarID, events)
	if err != nil {
		return PublishState{}, err
	}
	availability, availabilityErr := EvolveAvailability(c.NPCAvatarID, events)
	if availabilityErr != nil {
		return PublishState{}, availabilityErr
	}
	name, nameErr := EvolveCurrentName(c.NPCAvatarID, events)
	if nameErr != nil {
		return PublishState{}, nameErr
	}
	npcDeckIDs, npcDeckErr := EvolveDecks(c.NPCAvatarID, events)
	if npcDeckErr != nil {
		return PublishState{}, npcDeckErr
	}
	npcDeckReferences := make(map[npcdeck.ID]master.PublishReference, len(c.NPCDeckIDs))
	for _, npcDeckID := range c.NPCDeckIDs {
		reference, referenceErr := npcdeck.EvolvePublishReference(npcDeckID, events)
		if referenceErr != nil {
			return PublishState{}, referenceErr
		}
		npcDeckReferences[npcDeckID] = reference
	}
	npcMindsetIDs, npcMindsetErr := EvolveMindsets(c.NPCAvatarID, events)
	if npcMindsetErr != nil {
		return PublishState{}, npcMindsetErr
	}
	npcMindsetReferences := make(map[npcmindset.ID]master.PublishReference, len(c.NPCMindsetIDs))
	for _, npcMindsetID := range c.NPCMindsetIDs {
		reference, referenceErr := npcmindset.EvolvePublishReference(npcMindsetID, events)
		if referenceErr != nil {
			return PublishState{}, referenceErr
		}
		npcMindsetReferences[npcMindsetID] = reference
	}
	return PublishState{
		Lifecycle:            lifecycle,
		Availability:         availability,
		Name:                 name,
		NPCDeckIDs:           npcDeckIDs,
		NPCDeckReferences:    npcDeckReferences,
		NPCMindsetIDs:        npcMindsetIDs,
		NPCMindsetReferences: npcMindsetReferences,
	}, nil
}

// 使用不可なら中身を確かめない（card.PublishCommand と同じ）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if !slices.Equal(state.NPCDeckIDs, c.NPCDeckIDs) ||
		!slices.Equal(state.NPCMindsetIDs, c.NPCMindsetIDs) {
		return nil, domain.ErrRevisionConflict
	}
	if state.Availability == master.AvailabilityAvailable {
		if problems := publishProblems(state); len(problems) > 0 {
			return nil, &NotPublishableError{Problems: problems}
		}
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		NPCAvatarID:           c.NPCAvatarID,
		Name:                  state.Name,
		Availability:          state.Availability,
		NPCDeckIDs:            append([]npcdeck.ID{}, state.NPCDeckIDs...),
		NPCMindsetIDs:         append([]npcmindset.ID{}, state.NPCMindsetIDs...),
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func publishProblems(state PublishState) []PublishProblem {
	var problems []PublishProblem
	if len(state.NPCDeckIDs) == 0 {
		problems = append(problems, NPCDeckMissing{})
	}
	if len(state.NPCMindsetIDs) == 0 {
		problems = append(problems, NPCMindsetMissing{})
	}
	unavailableNPCDeckIDs, unpublishedNPCDeckIDs := unusableReferences(
		state.NPCDeckIDs, state.NPCDeckReferences,
	)
	if len(unavailableNPCDeckIDs) > 0 {
		problems = append(problems, NPCDecksUnavailable{NPCDeckIDs: unavailableNPCDeckIDs})
	}
	if len(unpublishedNPCDeckIDs) > 0 {
		problems = append(problems, NPCDecksUnpublished{NPCDeckIDs: unpublishedNPCDeckIDs})
	}
	unavailableNPCMindsetIDs, unpublishedNPCMindsetIDs := unusableReferences(
		state.NPCMindsetIDs, state.NPCMindsetReferences,
	)
	if len(unavailableNPCMindsetIDs) > 0 {
		problems = append(problems, NPCMindsetsUnavailable{NPCMindsetIDs: unavailableNPCMindsetIDs})
	}
	if len(unpublishedNPCMindsetIDs) > 0 {
		problems = append(problems, NPCMindsetsUnpublished{NPCMindsetIDs: unpublishedNPCMindsetIDs})
	}
	return problems
}

// 使用可でないものと、公開したことが無いもの（割り当てた順）。どちらにも当たるものは両方に入れる（両方を直さないと公開できないため）
func unusableReferences[I comparable](assigned []I, references map[I]master.PublishReference) ([]I, []I) {
	var unavailable, unpublished []I
	for _, id := range assigned {
		if !references[id].Available {
			unavailable = append(unavailable, id)
		}
		if !references[id].Published {
			unpublished = append(unpublished, id)
		}
	}
	return unavailable, unpublished
}
