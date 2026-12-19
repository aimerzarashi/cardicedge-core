package npcavatar

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 思考パターンの割り当て。SetDecksCommand と同じ形
type SetMindsetsCommand struct {
	NPCAvatarID         ID
	NPCMindsetIDs       []npcmindset.ID
	ChangedByOperatorID operator.ID
}

// 使うデッキと分ける理由は SetDecksCommand と同じ（互いの revision を古くしない）
func (c SetMindsetsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.NPCAvatarID), MindsetsSpecTag(c.NPCAvatarID)}
}

// 割り当てる思考パターンのライフサイクルと使用可否のタグ。読む理由と revision と比べない理由は SetDecksCommand と同じ
func (c SetMindsetsCommand) ReferenceTags() []domain.Tag {
	tags := make([]domain.Tag, 0, 2*len(c.NPCMindsetIDs))
	for _, npcMindsetID := range c.NPCMindsetIDs {
		tags = append(tags, npcmindset.LifecycleTag(npcMindsetID), npcmindset.AvailabilityTag(npcMindsetID))
	}
	return tags
}

type SetMindsetsState struct {
	Lifecycle Lifecycle
	// 今割り当てている思考パターン（割り当てた順）
	NPCMindsetIDs []npcmindset.ID
	// 割り当てる思考パターンのライフサイクルの状態（読むタグで読む）。登録されていない思考パターンは npcmindset.Unregistered
	NPCMindsetLifecycles map[npcmindset.ID]npcmindset.Lifecycle
	// 無い（登録していない・削除した）ものを除くのはライフサイクルの役目で、ここは使用可否だけを持つ
	NPCMindsetAvailabilities map[npcmindset.ID]master.Availability
}

func (c SetMindsetsCommand) Evolve(events []domain.RecordedEvent) (SetMindsetsState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCAvatarID, events)
	if err != nil {
		return SetMindsetsState{}, err
	}
	assigned, assignedErr := EvolveMindsets(c.NPCAvatarID, events)
	if assignedErr != nil {
		return SetMindsetsState{}, assignedErr
	}
	npcMindsetLifecycles := make(map[npcmindset.ID]npcmindset.Lifecycle, len(c.NPCMindsetIDs))
	npcMindsetAvailabilities := make(map[npcmindset.ID]master.Availability, len(c.NPCMindsetIDs))
	for _, npcMindsetID := range c.NPCMindsetIDs {
		npcMindsetLifecycle, npcMindsetErr := npcmindset.EvolveLifecycle(npcMindsetID, events)
		if npcMindsetErr != nil {
			return SetMindsetsState{}, npcMindsetErr
		}
		npcMindsetLifecycles[npcMindsetID] = npcMindsetLifecycle
		npcMindsetAvailability, availabilityErr := npcmindset.EvolveAvailability(npcMindsetID, events)
		if availabilityErr != nil {
			return SetMindsetsState{}, availabilityErr
		}
		npcMindsetAvailabilities[npcMindsetID] = npcMindsetAvailability
	}
	return SetMindsetsState{
		Lifecycle:                lifecycle,
		NPCMindsetIDs:            assigned,
		NPCMindsetLifecycles:     npcMindsetLifecycles,
		NPCMindsetAvailabilities: npcMindsetAvailabilities,
	}, nil
}

// 状態を見ない理由と出し方、新しく割り当てるものが使用可だけなのは SetDecksCommand.Decide と同じ
func (c SetMindsetsCommand) Decide(state SetMindsetsState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if duplicated(c.NPCMindsetIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(c.NPCMindsetIDs, state.NPCMindsetIDs)
	assigned := missingFrom(state.NPCMindsetIDs, c.NPCMindsetIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	unavailable := unavailableNPCMindsets(assigned, state.NPCMindsetLifecycles, state.NPCMindsetAvailabilities)
	if unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &MindsetsUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCAvatarID:            c.NPCAvatarID,
			NPCMindsetIDs:          unassigned,
			UnassignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &MindsetsAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			NPCAvatarID:          c.NPCAvatarID,
			NPCMindsetIDs:        assigned,
			AssignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 使えないものの集め方は unavailableNPCDecks と同じ
func unavailableNPCMindsets(
	assigned []npcmindset.ID,
	lifecycles map[npcmindset.ID]npcmindset.Lifecycle,
	availabilities map[npcmindset.ID]master.Availability,
) *AssignmentUnavailableError[npcmindset.ID] {
	var unavailable AssignmentUnavailableError[npcmindset.ID]
	for _, npcMindsetID := range assigned {
		_, registered := lifecycles[npcMindsetID].(npcmindset.Registered)
		switch {
		case !registered:
			unavailable.NotFoundIDs = append(unavailable.NotFoundIDs, npcMindsetID)
		case availabilities[npcMindsetID] != master.AvailabilityAvailable:
			unavailable.UnavailableIDs = append(unavailable.UnavailableIDs, npcMindsetID)
		}
	}
	if len(unavailable.NotFoundIDs) == 0 && len(unavailable.UnavailableIDs) == 0 {
		return nil
	}
	return &unavailable
}
