package npcavatar

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// 使うデッキのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかの面・リソースのイベントも並ぶため）
func EvolveNPCAvatarDecks(initial NPCAvatarState, events []domain.RecordedEvent) (NPCAvatarState, error) {
	return evolve(initial, events, npcAvatarDecksSpecTagType, evolveNPCAvatarDecks)
}

// EvolveNPCAvatarDecks と同じ形で、使う思考パターンのタグを持つイベントだけを当てる
func EvolveNPCAvatarMindsets(initial NPCAvatarState, events []domain.RecordedEvent) (NPCAvatarState, error) {
	return evolve(initial, events, npcAvatarMindsetsSpecTagType, evolveNPCAvatarMindsets)
}

// EvolveNPCAvatarDecks と同じ形で、ライフサイクルの状態のタグを持つイベントだけを当てる
func EvolveNPCAvatarLifecycle(initial NPCAvatarState, events []domain.RecordedEvent) (NPCAvatarState, error) {
	return evolve(initial, events, npcAvatarLifecycleTagType, evolveNPCAvatarLifecycle)
}

func evolve(
	initial NPCAvatarState, events []domain.RecordedEvent, tagType domain.TagType, apply func(NPCAvatarState, domain.Event) (NPCAvatarState, error),
) (NPCAvatarState, error) {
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
	case UnregisteredNPCAvatar:
		s.Versions = versions
		return s, nil
	case NPCAvatarDecks:
		s.Versions, s.Position = versions, position
		return s, nil
	case NPCAvatarMindsets:
		s.Versions, s.Position = versions, position
		return s, nil
	case NPCAvatarLifecycle:
		s.Versions, s.Position = versions, position
		return s, nil
	case DeletedNPCAvatar:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidNPCAvatarState
	}
}

func positionOf(state NPCAvatarState) int64 {
	switch s := state.(type) {
	case NPCAvatarDecks:
		return s.Position
	case NPCAvatarMindsets:
		return s.Position
	case NPCAvatarLifecycle:
		return s.Position
	case DeletedNPCAvatar:
		return s.Position
	default:
		return 0
	}
}

// 一覧は写して持つ（イベントのスライスと同じ配列を持つと、片方を書き換えたときにもう片方も変わるため）
func evolveNPCAvatarDecks(state NPCAvatarState, event domain.Event) (NPCAvatarState, error) {
	switch e := event.(type) {
	case *NPCAvatarRegisteredEvent:
		if _, ok := state.(UnregisteredNPCAvatar); !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		return NPCAvatarDecks{ID: e.NPCAvatarID, PublicID: e.PublicID}, nil
	case *NPCAvatarDecksUnassignedEvent:
		avatar, ok := state.(NPCAvatarDecks)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		avatar.NPCDeckIDs = slices.DeleteFunc(slices.Clone(avatar.NPCDeckIDs), func(id npcdeck.ID) bool { return slices.Contains(e.NPCDeckIDs, id) })
		return avatar, nil
	case *NPCAvatarDecksAssignedEvent:
		avatar, ok := state.(NPCAvatarDecks)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		avatar.NPCDeckIDs = append(slices.Clone(avatar.NPCDeckIDs), e.NPCDeckIDs...)
		return avatar, nil
	case *NPCAvatarDeletedEvent:
		avatar, ok := state.(NPCAvatarDecks)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		return DeletedNPCAvatar{ID: avatar.ID}, nil
	default:
		return nil, ErrInvalidNPCAvatarState
	}
}

func evolveNPCAvatarMindsets(state NPCAvatarState, event domain.Event) (NPCAvatarState, error) {
	switch e := event.(type) {
	case *NPCAvatarRegisteredEvent:
		if _, ok := state.(UnregisteredNPCAvatar); !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		return NPCAvatarMindsets{ID: e.NPCAvatarID}, nil
	case *NPCAvatarMindsetsUnassignedEvent:
		avatar, ok := state.(NPCAvatarMindsets)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		avatar.NPCMindsetIDs = slices.DeleteFunc(slices.Clone(avatar.NPCMindsetIDs), func(id npcmindset.ID) bool { return slices.Contains(e.NPCMindsetIDs, id) })
		return avatar, nil
	case *NPCAvatarMindsetsAssignedEvent:
		avatar, ok := state.(NPCAvatarMindsets)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		avatar.NPCMindsetIDs = append(slices.Clone(avatar.NPCMindsetIDs), e.NPCMindsetIDs...)
		return avatar, nil
	case *NPCAvatarDeletedEvent:
		avatar, ok := state.(NPCAvatarMindsets)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		return DeletedNPCAvatar{ID: avatar.ID}, nil
	default:
		return nil, ErrInvalidNPCAvatarState
	}
}

func evolveNPCAvatarLifecycle(state NPCAvatarState, event domain.Event) (NPCAvatarState, error) {
	switch e := event.(type) {
	case *NPCAvatarRegisteredEvent:
		if _, ok := state.(UnregisteredNPCAvatar); !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		return NPCAvatarLifecycle{ID: e.NPCAvatarID, Status: StatusDraft}, nil
	case *NPCAvatarPublishedEvent:
		avatar, ok := state.(NPCAvatarLifecycle)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		status, _, err := avatar.Status.Publish()
		if err != nil {
			return nil, err
		}
		avatar.Status = status
		return avatar, nil
	case *NPCAvatarRetiredEvent:
		avatar, ok := state.(NPCAvatarLifecycle)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		status, _, err := avatar.Status.Retire()
		if err != nil {
			return nil, err
		}
		avatar.Status = status
		return avatar, nil
	case *NPCAvatarDeletedEvent:
		avatar, ok := state.(NPCAvatarLifecycle)
		if !ok {
			return nil, ErrInvalidNPCAvatarState
		}
		return DeletedNPCAvatar{ID: avatar.ID}, nil
	default:
		return nil, ErrInvalidNPCAvatarState
	}
}
