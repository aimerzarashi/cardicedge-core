package starterset

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// このスターターセットの配るデッキのタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかの面・リソースのイベントも並ぶため。
// タグの種類でなく値まで比べるのは、公開の枠のタグで読むと、ほかのスターターセットの公開・使用不可（同じ種類のライフサイクルのタグを持つ）も並ぶため）
func EvolveStarterSetGrantDecks(initial StarterSetState, events []domain.RecordedEvent) (StarterSetState, error) {
	return evolve(initial, events, StarterSetGrantDecksSpecTag, evolveStarterSetGrantDecks)
}

// EvolveStarterSetGrantDecks と同じ形で、解放するボードのタグを持つイベントだけを当てる
func EvolveStarterSetUnlockBoards(initial StarterSetState, events []domain.RecordedEvent) (StarterSetState, error) {
	return evolve(initial, events, StarterSetUnlockBoardsSpecTag, evolveStarterSetUnlockBoards)
}

// EvolveStarterSetGrantDecks と同じ形で、解放する NPC のアバターのタグを持つイベントだけを当てる
func EvolveStarterSetUnlockNPCAvatars(initial StarterSetState, events []domain.RecordedEvent) (StarterSetState, error) {
	return evolve(initial, events, StarterSetUnlockNPCAvatarsSpecTag, evolveStarterSetUnlockNPCAvatars)
}

// EvolveStarterSetGrantDecks と同じ形で、ライフサイクルの状態のタグを持つイベントだけを当てる
func EvolveStarterSetLifecycle(initial StarterSetState, events []domain.RecordedEvent) (StarterSetState, error) {
	return evolve(initial, events, StarterSetLifecycleTag, evolveStarterSetLifecycle)
}

func evolve(
	initial StarterSetState, events []domain.RecordedEvent, tagOf func(ID) domain.Tag, apply func(StarterSetState, domain.Event) (StarterSetState, error),
) (StarterSetState, error) {
	tag := tagOf(idOf(initial))
	state := initial
	versions := initial.GetVersions()
	position := positionOf(initial)
	for _, recorded := range events {
		if !slices.Contains(recorded.Event.Tags(), tag) {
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
	case UnregisteredStarterSet:
		s.Versions = versions
		return s, nil
	case StarterSetGrantDecks:
		s.Versions, s.Position = versions, position
		return s, nil
	case StarterSetUnlockBoards:
		s.Versions, s.Position = versions, position
		return s, nil
	case StarterSetUnlockNPCAvatars:
		s.Versions, s.Position = versions, position
		return s, nil
	case StarterSetLifecycle:
		s.Versions, s.Position = versions, position
		return s, nil
	case DeletedStarterSet:
		s.Versions, s.Position = versions, position
		return s, nil
	default:
		return nil, ErrInvalidStarterSetState
	}
}

func idOf(state StarterSetState) ID {
	switch s := state.(type) {
	case UnregisteredStarterSet:
		return s.ID
	case StarterSetGrantDecks:
		return s.ID
	case StarterSetUnlockBoards:
		return s.ID
	case StarterSetUnlockNPCAvatars:
		return s.ID
	case StarterSetLifecycle:
		return s.ID
	case DeletedStarterSet:
		return s.ID
	default:
		return 0
	}
}

func positionOf(state StarterSetState) int64 {
	switch s := state.(type) {
	case StarterSetGrantDecks:
		return s.Position
	case StarterSetUnlockBoards:
		return s.Position
	case StarterSetUnlockNPCAvatars:
		return s.Position
	case StarterSetLifecycle:
		return s.Position
	case DeletedStarterSet:
		return s.Position
	default:
		return 0
	}
}

// 一覧は写して持つ（イベントのスライスと同じ配列を持つと、片方を書き換えたときにもう片方も変わるため）
func evolveStarterSetGrantDecks(state StarterSetState, event domain.Event) (StarterSetState, error) {
	switch e := event.(type) {
	case *StarterSetRegisteredEvent:
		if _, ok := state.(UnregisteredStarterSet); !ok {
			return nil, ErrInvalidStarterSetState
		}
		return StarterSetGrantDecks{ID: e.StarterSetID, PublicID: e.PublicID}, nil
	case *StarterSetGrantDecksUnassignedEvent:
		set, ok := state.(StarterSetGrantDecks)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		set.GrantDeckIDs = slices.DeleteFunc(slices.Clone(set.GrantDeckIDs), func(id grantdeck.ID) bool { return slices.Contains(e.GrantDeckIDs, id) })
		return set, nil
	case *StarterSetGrantDecksAssignedEvent:
		set, ok := state.(StarterSetGrantDecks)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		set.GrantDeckIDs = append(slices.Clone(set.GrantDeckIDs), e.GrantDeckIDs...)
		return set, nil
	case *StarterSetDeletedEvent:
		set, ok := state.(StarterSetGrantDecks)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		return DeletedStarterSet{ID: set.ID}, nil
	default:
		return nil, ErrInvalidStarterSetState
	}
}

func evolveStarterSetUnlockBoards(state StarterSetState, event domain.Event) (StarterSetState, error) {
	switch e := event.(type) {
	case *StarterSetRegisteredEvent:
		if _, ok := state.(UnregisteredStarterSet); !ok {
			return nil, ErrInvalidStarterSetState
		}
		return StarterSetUnlockBoards{ID: e.StarterSetID}, nil
	case *StarterSetUnlockBoardsUnassignedEvent:
		set, ok := state.(StarterSetUnlockBoards)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		set.BoardIDs = slices.DeleteFunc(slices.Clone(set.BoardIDs), func(id board.ID) bool { return slices.Contains(e.BoardIDs, id) })
		return set, nil
	case *StarterSetUnlockBoardsAssignedEvent:
		set, ok := state.(StarterSetUnlockBoards)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		set.BoardIDs = append(slices.Clone(set.BoardIDs), e.BoardIDs...)
		return set, nil
	case *StarterSetDeletedEvent:
		set, ok := state.(StarterSetUnlockBoards)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		return DeletedStarterSet{ID: set.ID}, nil
	default:
		return nil, ErrInvalidStarterSetState
	}
}

func evolveStarterSetUnlockNPCAvatars(state StarterSetState, event domain.Event) (StarterSetState, error) {
	switch e := event.(type) {
	case *StarterSetRegisteredEvent:
		if _, ok := state.(UnregisteredStarterSet); !ok {
			return nil, ErrInvalidStarterSetState
		}
		return StarterSetUnlockNPCAvatars{ID: e.StarterSetID}, nil
	case *StarterSetUnlockNPCAvatarsUnassignedEvent:
		set, ok := state.(StarterSetUnlockNPCAvatars)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		set.NPCAvatarIDs = slices.DeleteFunc(slices.Clone(set.NPCAvatarIDs), func(id npcavatar.ID) bool { return slices.Contains(e.NPCAvatarIDs, id) })
		return set, nil
	case *StarterSetUnlockNPCAvatarsAssignedEvent:
		set, ok := state.(StarterSetUnlockNPCAvatars)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		set.NPCAvatarIDs = append(slices.Clone(set.NPCAvatarIDs), e.NPCAvatarIDs...)
		return set, nil
	case *StarterSetDeletedEvent:
		set, ok := state.(StarterSetUnlockNPCAvatars)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		return DeletedStarterSet{ID: set.ID}, nil
	default:
		return nil, ErrInvalidStarterSetState
	}
}

func evolveStarterSetLifecycle(state StarterSetState, event domain.Event) (StarterSetState, error) {
	switch e := event.(type) {
	case *StarterSetRegisteredEvent:
		if _, ok := state.(UnregisteredStarterSet); !ok {
			return nil, ErrInvalidStarterSetState
		}
		return StarterSetLifecycle{ID: e.StarterSetID, Status: StatusDraft}, nil
	case *StarterSetPublishedEvent:
		set, ok := state.(StarterSetLifecycle)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		status, _, err := set.Status.Publish()
		if err != nil {
			return nil, err
		}
		set.Status = status
		return set, nil
	case *StarterSetRetiredEvent:
		set, ok := state.(StarterSetLifecycle)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		status, _, err := set.Status.Retire()
		if err != nil {
			return nil, err
		}
		set.Status = status
		return set, nil
	case *StarterSetDeletedEvent:
		set, ok := state.(StarterSetLifecycle)
		if !ok {
			return nil, ErrInvalidStarterSetState
		}
		return DeletedStarterSet{ID: set.ID}, nil
	default:
		return nil, ErrInvalidStarterSetState
	}
}
