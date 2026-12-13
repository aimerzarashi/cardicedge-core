package npcmindset

import (
	"maps"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// 行動の種類ごとの重みのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかの面・リソースのイベントも並ぶため）
func EvolveNPCMindsetActionWeights(initial NPCMindsetState, events []domain.RecordedEvent) (NPCMindsetState, error) {
	return evolve(initial, events, npcMindsetActionWeightsSpecTagType, evolveNPCMindsetActionWeights)
}

// EvolveNPCMindsetActionWeights と同じ形で、採点基準ごとの重みのタグを持つイベントだけを当てる
func EvolveNPCMindsetCriterionWeights(initial NPCMindsetState, events []domain.RecordedEvent) (NPCMindsetState, error) {
	return evolve(initial, events, npcMindsetCriterionWeightsSpecTagType, evolveNPCMindsetCriterionWeights)
}

// EvolveNPCMindsetActionWeights と同じ形で、ライフサイクルの状態のタグを持つイベントだけを当てる
func EvolveNPCMindsetLifecycle(initial NPCMindsetState, events []domain.RecordedEvent) (NPCMindsetState, error) {
	return evolve(initial, events, npcMindsetLifecycleTagType, evolveNPCMindsetLifecycle)
}

func evolve(
	initial NPCMindsetState, events []domain.RecordedEvent, tagType domain.TagType, apply func(NPCMindsetState, domain.Event) (NPCMindsetState, error),
) (NPCMindsetState, error) {
	state := initial
	versions := initial.GetVersions()
	position := positionOf(initial)
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, tagType) {
			continue
		}
		next, err := apply(state, recorded.Event)
		if err != nil {
			return nil, err
		}
		state = next
		versions = versions.Refresh(recorded.Tags)
		position = recorded.Position
	}
	switch s := state.(type) {
	case UnregisteredNPCMindset:
		s.Versions = versions
		return s, nil
	case NPCMindsetActionWeights:
		s.Versions, s.Position = versions, position
		return s, nil
	case NPCMindsetCriterionWeights:
		s.Versions, s.Position = versions, position
		return s, nil
	case NPCMindsetLifecycle:
		s.Versions, s.Position = versions, position
		return s, nil
	case DeletedNPCMindset:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidNPCMindsetState
	}
}

func positionOf(state NPCMindsetState) int64 {
	switch s := state.(type) {
	case NPCMindsetActionWeights:
		return s.Position
	case NPCMindsetCriterionWeights:
		return s.Position
	case NPCMindsetLifecycle:
		return s.Position
	case DeletedNPCMindset:
		return s.Position
	default:
		return 0
	}
}

// 重みの map は写して持つ（イベントの map と同じものを持つと、片方を書き換えたときにもう片方も変わるため）
func evolveNPCMindsetActionWeights(state NPCMindsetState, event domain.Event) (NPCMindsetState, error) {
	switch e := event.(type) {
	case *NPCMindsetRegisteredEvent:
		if _, ok := state.(UnregisteredNPCMindset); !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		return NPCMindsetActionWeights{ID: e.NPCMindsetID, PublicID: e.PublicID, ActionWeights: maps.Clone(e.ActionWeights)}, nil
	case *NPCMindsetActionWeightsChangedEvent:
		mindset, ok := state.(NPCMindsetActionWeights)
		if !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		mindset.ActionWeights = maps.Clone(e.ActionWeights)
		return mindset, nil
	case *NPCMindsetDeletedEvent:
		mindset, ok := state.(NPCMindsetActionWeights)
		if !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		return DeletedNPCMindset{ID: mindset.ID}, nil
	default:
		return nil, ErrInvalidNPCMindsetState
	}
}

func evolveNPCMindsetCriterionWeights(state NPCMindsetState, event domain.Event) (NPCMindsetState, error) {
	switch e := event.(type) {
	case *NPCMindsetRegisteredEvent:
		if _, ok := state.(UnregisteredNPCMindset); !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		return NPCMindsetCriterionWeights{ID: e.NPCMindsetID, CriterionWeights: maps.Clone(e.CriterionWeights)}, nil
	case *NPCMindsetCriterionWeightsChangedEvent:
		mindset, ok := state.(NPCMindsetCriterionWeights)
		if !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		mindset.CriterionWeights = maps.Clone(e.CriterionWeights)
		return mindset, nil
	case *NPCMindsetDeletedEvent:
		mindset, ok := state.(NPCMindsetCriterionWeights)
		if !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		return DeletedNPCMindset{ID: mindset.ID}, nil
	default:
		return nil, ErrInvalidNPCMindsetState
	}
}

func evolveNPCMindsetLifecycle(state NPCMindsetState, event domain.Event) (NPCMindsetState, error) {
	switch e := event.(type) {
	case *NPCMindsetRegisteredEvent:
		if _, ok := state.(UnregisteredNPCMindset); !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		return NPCMindsetLifecycle{ID: e.NPCMindsetID, Status: StatusDraft}, nil
	case *NPCMindsetPublishedEvent:
		mindset, ok := state.(NPCMindsetLifecycle)
		if !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		status, _, err := mindset.Status.Publish()
		if err != nil {
			return nil, err
		}
		mindset.Status = status
		return mindset, nil
	case *NPCMindsetRetiredEvent:
		mindset, ok := state.(NPCMindsetLifecycle)
		if !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		status, _, err := mindset.Status.Retire()
		if err != nil {
			return nil, err
		}
		mindset.Status = status
		return mindset, nil
	case *NPCMindsetDeletedEvent:
		mindset, ok := state.(NPCMindsetLifecycle)
		if !ok {
			return nil, ErrInvalidNPCMindsetState
		}
		return DeletedNPCMindset{ID: mindset.ID}, nil
	default:
		return nil, ErrInvalidNPCMindsetState
	}
}
