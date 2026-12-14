package starterset

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今の割り当て・状態・名前を組み立て、判断に要る値だけを State に写す

func EvolveStarterSetRegister(
	starterSetID ID, name Name, events []domain.RecordedEvent,
) (StarterSetRegisterState, error) {
	_, registered, err := EvolveStarterSetLifecycleStatus(starterSetID, events)
	if err != nil {
		return StarterSetRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っているスターターセットは見ない
	_, used, err := evolveNameUse(name, events)
	if err != nil {
		return StarterSetRegisterState{}, err
	}
	return StarterSetRegisterState{Registered: registered, NameUsed: used}, nil
}

// grantDeckIDs は割り当てる配布デッキ（境界の読むタグ）
func EvolveStarterSetSetGrantDecks(
	starterSetID ID, grantDeckIDs []grantdeck.ID, events []domain.RecordedEvent,
) (StarterSetSetGrantDecksState, error) {
	assigned, exists, err := evolveGrantDecks(starterSetID, events)
	if err != nil {
		return StarterSetSetGrantDecksState{}, err
	}
	if !exists {
		return StarterSetSetGrantDecksState{}, ErrStarterSetNotFound
	}
	statuses := make(map[grantdeck.ID]grantdeck.Status, len(grantDeckIDs))
	for _, grantDeckID := range grantDeckIDs {
		status, registered, statusErr := grantdeck.EvolveGrantDeckLifecycleStatus(grantDeckID, events)
		if statusErr != nil {
			return StarterSetSetGrantDecksState{}, statusErr
		}
		if registered {
			statuses[grantDeckID] = status
		}
	}
	return StarterSetSetGrantDecksState{GrantDeckIDs: assigned, GrantDeckStatuses: statuses}, nil
}

// boardIDs は割り当てるボード（境界の読むタグ）
func EvolveStarterSetSetUnlockBoards(
	starterSetID ID, boardIDs []board.ID, events []domain.RecordedEvent,
) (StarterSetSetUnlockBoardsState, error) {
	assigned, exists, err := evolveUnlockBoards(starterSetID, events)
	if err != nil {
		return StarterSetSetUnlockBoardsState{}, err
	}
	if !exists {
		return StarterSetSetUnlockBoardsState{}, ErrStarterSetNotFound
	}
	statuses := make(map[board.ID]board.Status, len(boardIDs))
	for _, boardID := range boardIDs {
		status, registered, statusErr := board.EvolveBoardLifecycleStatus(boardID, events)
		if statusErr != nil {
			return StarterSetSetUnlockBoardsState{}, statusErr
		}
		if registered {
			statuses[boardID] = status
		}
	}
	return StarterSetSetUnlockBoardsState{BoardIDs: assigned, BoardStatuses: statuses}, nil
}

// npcAvatarIDs は割り当てる NPC のアバター（境界の読むタグ）
func EvolveStarterSetSetUnlockNPCAvatars(
	starterSetID ID, npcAvatarIDs []npcavatar.ID, events []domain.RecordedEvent,
) (StarterSetSetUnlockNPCAvatarsState, error) {
	assigned, exists, err := evolveUnlockNPCAvatars(starterSetID, events)
	if err != nil {
		return StarterSetSetUnlockNPCAvatarsState{}, err
	}
	if !exists {
		return StarterSetSetUnlockNPCAvatarsState{}, ErrStarterSetNotFound
	}
	statuses := make(map[npcavatar.ID]npcavatar.Status, len(npcAvatarIDs))
	for _, npcAvatarID := range npcAvatarIDs {
		status, registered, statusErr := npcavatar.EvolveNPCAvatarLifecycleStatus(npcAvatarID, events)
		if statusErr != nil {
			return StarterSetSetUnlockNPCAvatarsState{}, statusErr
		}
		if registered {
			statuses[npcAvatarID] = status
		}
	}
	return StarterSetSetUnlockNPCAvatarsState{NPCAvatarIDs: assigned, NPCAvatarStatuses: statuses}, nil
}

// 公開・使用不可の Evolve は publication_evolve.go

func EvolveStarterSetDelete(starterSetID ID, events []domain.RecordedEvent) (StarterSetDeleteState, error) {
	status, err := existingStatus(starterSetID, events)
	if err != nil {
		return StarterSetDeleteState{}, err
	}
	current, registered, err := evolveCurrentName(starterSetID, events)
	if err != nil {
		return StarterSetDeleteState{}, err
	}
	// 登録はスターターセットと名前を 1 回で保存するので、スターターセットがあれば名前もある
	if !registered {
		return StarterSetDeleteState{}, ErrInvalidStarterSetNameState
	}
	return StarterSetDeleteState{Status: status, Name: current}, nil
}

// ライフサイクルの状態。ほかのリソースの判断も、スターターセットを読むのに使いうる。
// このスターターセットのライフサイクルのタグを持つイベントだけを当てる（公開の枠のタグで読むと、ほかのスターターセットの公開・使用不可も並ぶため）。
// 登録していない・削除したなら exists が false
func EvolveStarterSetLifecycleStatus(starterSetID ID, events []domain.RecordedEvent) (Status, bool, error) {
	var status Status
	registered, deleted := false, false
	tag := StarterSetLifecycleTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidStarterSetState
		}
		switch recorded.Event.(type) {
		case *StarterSetRegisteredEvent:
			if registered {
				return "", false, ErrInvalidStarterSetState
			}
			status, registered = StatusDraft, true
		case *StarterSetPublishedEvent:
			if !registered {
				return "", false, ErrInvalidStarterSetState
			}
			next, _, err := status.Publish()
			if err != nil {
				return "", false, err
			}
			status = next
		case *StarterSetRetiredEvent:
			if !registered {
				return "", false, ErrInvalidStarterSetState
			}
			next, _, err := status.Retire()
			if err != nil {
				return "", false, err
			}
			status = next
		case *StarterSetDeletedEvent:
			if !registered {
				return "", false, ErrInvalidStarterSetState
			}
			deleted = true
		default:
			return "", false, ErrInvalidStarterSetState
		}
	}
	return status, registered && !deleted, nil
}

func existingStatus(starterSetID ID, events []domain.RecordedEvent) (Status, error) {
	status, exists, err := EvolveStarterSetLifecycleStatus(starterSetID, events)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrStarterSetNotFound
	}
	return status, nil
}

// 配るデッキのタグを持つイベントを順に当てて、今の一覧を作る。登録していない・削除したなら exists が false。
// 一覧は写して持つ（イベントのスライスと同じ配列を持つと、片方を書き換えたときにもう片方も変わるため）
func evolveGrantDecks(starterSetID ID, events []domain.RecordedEvent) ([]grantdeck.ID, bool, error) {
	var assigned []grantdeck.ID
	registered, deleted := false, false
	tag := StarterSetGrantDecksSpecTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidStarterSetState
		}
		switch e := recorded.Event.(type) {
		case *StarterSetRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidStarterSetState
			}
			registered = true
		case *StarterSetGrantDecksUnassignedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id grantdeck.ID) bool { return slices.Contains(e.GrantDeckIDs, id) },
			)
		case *StarterSetGrantDecksAssignedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			assigned = append(slices.Clone(assigned), e.GrantDeckIDs...)
		case *StarterSetDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidStarterSetState
		}
	}
	return assigned, registered && !deleted, nil
}

// 解放するボードのタグを持つイベントを順に当てる。持ち方は evolveGrantDecks と同じ
func evolveUnlockBoards(starterSetID ID, events []domain.RecordedEvent) ([]board.ID, bool, error) {
	var assigned []board.ID
	registered, deleted := false, false
	tag := StarterSetUnlockBoardsSpecTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidStarterSetState
		}
		switch e := recorded.Event.(type) {
		case *StarterSetRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidStarterSetState
			}
			registered = true
		case *StarterSetUnlockBoardsUnassignedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id board.ID) bool { return slices.Contains(e.BoardIDs, id) },
			)
		case *StarterSetUnlockBoardsAssignedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			assigned = append(slices.Clone(assigned), e.BoardIDs...)
		case *StarterSetDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidStarterSetState
		}
	}
	return assigned, registered && !deleted, nil
}

// 解放する NPC のアバターのタグを持つイベントを順に当てる。持ち方は evolveGrantDecks と同じ
func evolveUnlockNPCAvatars(starterSetID ID, events []domain.RecordedEvent) ([]npcavatar.ID, bool, error) {
	var assigned []npcavatar.ID
	registered, deleted := false, false
	tag := StarterSetUnlockNPCAvatarsSpecTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidStarterSetState
		}
		switch e := recorded.Event.(type) {
		case *StarterSetRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidStarterSetState
			}
			registered = true
		case *StarterSetUnlockNPCAvatarsUnassignedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id npcavatar.ID) bool { return slices.Contains(e.NPCAvatarIDs, id) },
			)
		case *StarterSetUnlockNPCAvatarsAssignedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			assigned = append(slices.Clone(assigned), e.NPCAvatarIDs...)
		case *StarterSetDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidStarterSetState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidStarterSetState
		}
	}
	return assigned, registered && !deleted, nil
}
