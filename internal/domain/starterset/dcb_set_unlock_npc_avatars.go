package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 解放する NPC のアバターの割り当て。SetUnlockPresetDecksCommand と同じ形
type SetUnlockNPCAvatarsCommand struct {
	StarterSetID        ID
	NPCAvatarIDs        []npcavatar.ID
	ChangedByOperatorID operator.ID
}

// 書くのは解放する NPC のアバターのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る
func (c SetUnlockNPCAvatarsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StarterSetID), UnlockNPCAvatarsSpecTag(c.StarterSetID)}
}

// 割り当てる NPC のアバターのライフサイクルと使用可否のタグ。読む理由は SetUnlockPresetDecksCommand と同じ
func (c SetUnlockNPCAvatarsCommand) ReferenceTags() []domain.Tag {
	tags := make([]domain.Tag, 0, 2*len(c.NPCAvatarIDs))
	for _, npcAvatarID := range c.NPCAvatarIDs {
		tags = append(tags, npcavatar.LifecycleTag(npcAvatarID), npcavatar.AvailabilityTag(npcAvatarID))
	}
	return tags
}

type SetUnlockNPCAvatarsState struct {
	Lifecycle Lifecycle
	// 今解放する NPC のアバター（割り当てた順）
	NPCAvatarIDs []npcavatar.ID
	// 割り当てる NPC のアバターのライフサイクルの状態（読むタグで読む）。登録していない NPC のアバターは npcavatar.Unregistered
	NPCAvatarLifecycles map[npcavatar.ID]npcavatar.Lifecycle
	// 無い（登録していない・削除した）ものを除くのはライフサイクルの役目で、ここは使用可否だけを持つ
	NPCAvatarAvailabilities map[npcavatar.ID]master.Availability
}

func (c SetUnlockNPCAvatarsCommand) Evolve(events []domain.RecordedEvent) (SetUnlockNPCAvatarsState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return SetUnlockNPCAvatarsState{}, err
	}
	assigned, assignedErr := EvolveUnlockNPCAvatars(c.StarterSetID, events)
	if assignedErr != nil {
		return SetUnlockNPCAvatarsState{}, assignedErr
	}
	npcAvatarLifecycles := make(map[npcavatar.ID]npcavatar.Lifecycle, len(c.NPCAvatarIDs))
	npcAvatarAvailabilities := make(map[npcavatar.ID]master.Availability, len(c.NPCAvatarIDs))
	for _, npcAvatarID := range c.NPCAvatarIDs {
		npcAvatarLifecycle, npcAvatarErr := npcavatar.EvolveLifecycle(npcAvatarID, events)
		if npcAvatarErr != nil {
			return SetUnlockNPCAvatarsState{}, npcAvatarErr
		}
		npcAvatarLifecycles[npcAvatarID] = npcAvatarLifecycle
		npcAvatarAvailability, availabilityErr := npcavatar.EvolveAvailability(npcAvatarID, events)
		if availabilityErr != nil {
			return SetUnlockNPCAvatarsState{}, availabilityErr
		}
		npcAvatarAvailabilities[npcAvatarID] = npcAvatarAvailability
	}
	return SetUnlockNPCAvatarsState{
		Lifecycle:               lifecycle,
		NPCAvatarIDs:            assigned,
		NPCAvatarLifecycles:     npcAvatarLifecycles,
		NPCAvatarAvailabilities: npcAvatarAvailabilities,
	}, nil
}

// 解放する NPC のアバターのタグを持つイベントを順に当てる。持ち方は EvolveUnlockPresetDecks と同じ
func EvolveUnlockNPCAvatars(starterSetID ID, events []domain.RecordedEvent) ([]npcavatar.ID, error) {
	var assigned []npcavatar.ID
	tag := UnlockNPCAvatarsSpecTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			assigned = nil
		case *UnlockNPCAvatarsUnassignedEvent:
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id npcavatar.ID) bool { return slices.Contains(e.NPCAvatarIDs, id) },
			)
		case *UnlockNPCAvatarsAssignedEvent:
			assigned = append(slices.Clone(assigned), e.NPCAvatarIDs...)
		default:
			return nil, ErrInvalidStarterSetState
		}
	}
	return assigned, nil
}

// 状態を見ない理由と出し方、新しく割り当てるものが使用可だけなのは SetUnlockPresetDecksCommand と同じ
func (c SetUnlockNPCAvatarsCommand) Decide(state SetUnlockNPCAvatarsState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if duplicated(c.NPCAvatarIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(c.NPCAvatarIDs, state.NPCAvatarIDs)
	assigned := missingFrom(state.NPCAvatarIDs, c.NPCAvatarIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := state.unavailable(assigned); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &UnlockNPCAvatarsUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           c.StarterSetID,
			NPCAvatarIDs:           unassigned,
			UnassignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &UnlockNPCAvatarsAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			StarterSetID:         c.StarterSetID,
			NPCAvatarIDs:         assigned,
			AssignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 使えないものの分け方は SetUnlockPresetDecksState.unavailable と同じ
func (s SetUnlockNPCAvatarsState) unavailable(
	assigned []npcavatar.ID,
) *AssignmentUnavailableError[npcavatar.ID] {
	var unavailable AssignmentUnavailableError[npcavatar.ID]
	for _, npcAvatarID := range assigned {
		_, registered := s.NPCAvatarLifecycles[npcAvatarID].(npcavatar.Registered)
		switch {
		case !registered:
			unavailable.NotFoundIDs = append(unavailable.NotFoundIDs, npcAvatarID)
		case s.NPCAvatarAvailabilities[npcAvatarID] != master.AvailabilityAvailable:
			unavailable.UnavailableIDs = append(unavailable.UnavailableIDs, npcAvatarID)
		}
	}
	if len(unavailable.NotFoundIDs) == 0 && len(unavailable.UnavailableIDs) == 0 {
		return nil
	}
	return &unavailable
}
