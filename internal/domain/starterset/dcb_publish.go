package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

// 公開した時点の姿（Snapshot）を出す。中身が前と同じでも出す（公開は何度もする操作で、変わったかはここで見ない。core#231）
// 参照先のタグは読む前に要るので、割り当ての ID は呼ぶ側が先に読んで入れる（読んだ後に割り当てが変わっていれば Decide が断る）
type PublishCommand struct {
	StarterSetID ID
	// 割り当てた順
	PresetDeckIDs         []presetdeck.ID
	BoardIDs              []board.ID
	NPCAvatarIDs          []npcavatar.ID
	PublishedByOperatorID operator.ID
}

// 公開する中身のタグは、画面が見た後に変わっていれば断る。公開のタグを revision と比べないのは、公開しただけで画面を古くしないため
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.StarterSetID),
		AvailabilityTag(c.StarterSetID),
		NameOwnerTag(c.StarterSetID),
		UnlockPresetDecksSpecTag(c.StarterSetID),
		UnlockBoardsSpecTag(c.StarterSetID),
		UnlockNPCAvatarsSpecTag(c.StarterSetID),
	}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	tags := []domain.Tag{PublicationTag(c.StarterSetID)}
	for _, presetDeckID := range c.PresetDeckIDs {
		tags = append(tags, presetdeck.PublishReferenceTags(presetDeckID)...)
	}
	for _, boardID := range c.BoardIDs {
		tags = append(tags, board.PublishReferenceTags(boardID)...)
	}
	for _, npcAvatarID := range c.NPCAvatarIDs {
		tags = append(tags, npcavatar.PublishReferenceTags(npcAvatarID)...)
	}
	return tags
}

type PublishState struct {
	Lifecycle            Lifecycle
	Availability         master.Availability
	Name                 Name
	PresetDeckIDs        []presetdeck.ID
	BoardIDs             []board.ID
	NPCAvatarIDs         []npcavatar.ID
	PresetDeckReferences map[presetdeck.ID]master.PublishReference
	BoardReferences      map[board.ID]master.PublishReference
	NPCAvatarReferences  map[npcavatar.ID]master.PublishReference
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return PublishState{}, err
	}
	availability, availabilityErr := EvolveAvailability(c.StarterSetID, events)
	if availabilityErr != nil {
		return PublishState{}, availabilityErr
	}
	name, nameErr := EvolveCurrentName(c.StarterSetID, events)
	if nameErr != nil {
		return PublishState{}, nameErr
	}
	presetDeckIDs, presetDeckErr := EvolveUnlockPresetDecks(c.StarterSetID, events)
	if presetDeckErr != nil {
		return PublishState{}, presetDeckErr
	}
	presetDeckReferences := make(map[presetdeck.ID]master.PublishReference, len(c.PresetDeckIDs))
	for _, presetDeckID := range c.PresetDeckIDs {
		reference, referenceErr := presetdeck.EvolvePublishReference(presetDeckID, events)
		if referenceErr != nil {
			return PublishState{}, referenceErr
		}
		presetDeckReferences[presetDeckID] = reference
	}
	boardIDs, boardsErr := EvolveUnlockBoards(c.StarterSetID, events)
	if boardsErr != nil {
		return PublishState{}, boardsErr
	}
	boardReferences := make(map[board.ID]master.PublishReference, len(c.BoardIDs))
	for _, boardID := range c.BoardIDs {
		reference, referenceErr := board.EvolvePublishReference(boardID, events)
		if referenceErr != nil {
			return PublishState{}, referenceErr
		}
		boardReferences[boardID] = reference
	}
	npcAvatarIDs, npcAvatarErr := EvolveUnlockNPCAvatars(c.StarterSetID, events)
	if npcAvatarErr != nil {
		return PublishState{}, npcAvatarErr
	}
	npcAvatarReferences := make(map[npcavatar.ID]master.PublishReference, len(c.NPCAvatarIDs))
	for _, npcAvatarID := range c.NPCAvatarIDs {
		reference, referenceErr := npcavatar.EvolvePublishReference(npcAvatarID, events)
		if referenceErr != nil {
			return PublishState{}, referenceErr
		}
		npcAvatarReferences[npcAvatarID] = reference
	}
	return PublishState{
		Lifecycle:            lifecycle,
		Availability:         availability,
		Name:                 name,
		PresetDeckIDs:        presetDeckIDs,
		PresetDeckReferences: presetDeckReferences,
		BoardIDs:             boardIDs,
		BoardReferences:      boardReferences,
		NPCAvatarIDs:         npcAvatarIDs,
		NPCAvatarReferences:  npcAvatarReferences,
	}, nil
}

// 使用不可なら中身を確かめない（card.PublishCommand と同じ）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if !slices.Equal(state.PresetDeckIDs, c.PresetDeckIDs) ||
		!slices.Equal(state.BoardIDs, c.BoardIDs) ||
		!slices.Equal(state.NPCAvatarIDs, c.NPCAvatarIDs) {
		return nil, domain.ErrRevisionConflict
	}
	if state.Availability == master.AvailabilityAvailable {
		if problems := publishProblems(state); len(problems) > 0 {
			return nil, &NotPublishableError{Problems: problems}
		}
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		StarterSetID:          c.StarterSetID,
		Name:                  state.Name,
		Availability:          state.Availability,
		PresetDeckIDs:         append([]presetdeck.ID{}, state.PresetDeckIDs...),
		BoardIDs:              append([]board.ID{}, state.BoardIDs...),
		NPCAvatarIDs:          append([]npcavatar.ID{}, state.NPCAvatarIDs...),
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func publishProblems(state PublishState) []PublishProblem {
	var problems []PublishProblem
	if len(state.PresetDeckIDs) == 0 {
		problems = append(problems, PresetDeckMissing{})
	}
	unavailablePresetDeckIDs, unpublishedPresetDeckIDs := unusableReferences(
		state.PresetDeckIDs, state.PresetDeckReferences,
	)
	if len(unavailablePresetDeckIDs) > 0 {
		problems = append(problems, PresetDecksUnavailable{PresetDeckIDs: unavailablePresetDeckIDs})
	}
	if len(unpublishedPresetDeckIDs) > 0 {
		problems = append(problems, PresetDecksUnpublished{PresetDeckIDs: unpublishedPresetDeckIDs})
	}
	unavailableBoardIDs, unpublishedBoardIDs := unusableReferences(
		state.BoardIDs, state.BoardReferences,
	)
	if len(unavailableBoardIDs) > 0 {
		problems = append(problems, BoardsUnavailable{BoardIDs: unavailableBoardIDs})
	}
	if len(unpublishedBoardIDs) > 0 {
		problems = append(problems, BoardsUnpublished{BoardIDs: unpublishedBoardIDs})
	}
	unavailableNPCAvatarIDs, unpublishedNPCAvatarIDs := unusableReferences(
		state.NPCAvatarIDs, state.NPCAvatarReferences,
	)
	if len(unavailableNPCAvatarIDs) > 0 {
		problems = append(problems, NPCAvatarsUnavailable{NPCAvatarIDs: unavailableNPCAvatarIDs})
	}
	if len(unpublishedNPCAvatarIDs) > 0 {
		problems = append(problems, NPCAvatarsUnpublished{NPCAvatarIDs: unpublishedNPCAvatarIDs})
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
