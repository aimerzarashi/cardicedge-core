package npcavatar

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// コマンドごとの Evolve は、境界で読んだイベントから下の小さな部品で今の割り当て・状態・名前を組み立て、判断に要る値だけを State に写す

func EvolveNPCAvatarRegister(npcAvatarID ID, name Name, events []domain.RecordedEvent) (NPCAvatarRegisterState, error) {
	_, registered, err := EvolveNPCAvatarLifecycleStatus(npcAvatarID, events)
	if err != nil {
		return NPCAvatarRegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っている NPC のアバターは見ない
	_, used, err := evolveNameUse(name, events)
	if err != nil {
		return NPCAvatarRegisterState{}, err
	}
	return NPCAvatarRegisterState{Registered: registered, NameUsed: used}, nil
}

// npcDeckIDs は割り当てるデッキ（境界の読むタグ）
func EvolveNPCAvatarSetDecks(
	npcAvatarID ID, npcDeckIDs []npcdeck.ID, events []domain.RecordedEvent,
) (NPCAvatarSetDecksState, error) {
	assigned, exists, err := evolveDecks(npcAvatarID, events)
	if err != nil {
		return NPCAvatarSetDecksState{}, err
	}
	if !exists {
		return NPCAvatarSetDecksState{}, ErrNPCAvatarNotFound
	}
	statuses := make(map[npcdeck.ID]npcdeck.Status, len(npcDeckIDs))
	for _, npcDeckID := range npcDeckIDs {
		status, registered, statusErr := npcdeck.EvolveNPCDeckLifecycleStatus(npcDeckID, events)
		if statusErr != nil {
			return NPCAvatarSetDecksState{}, statusErr
		}
		if registered {
			statuses[npcDeckID] = status
		}
	}
	return NPCAvatarSetDecksState{NPCDeckIDs: assigned, NPCDeckStatuses: statuses}, nil
}

// npcMindsetIDs は割り当てる思考パターン（境界の読むタグ）
func EvolveNPCAvatarSetMindsets(
	npcAvatarID ID, npcMindsetIDs []npcmindset.ID, events []domain.RecordedEvent,
) (NPCAvatarSetMindsetsState, error) {
	assigned, exists, err := evolveMindsets(npcAvatarID, events)
	if err != nil {
		return NPCAvatarSetMindsetsState{}, err
	}
	if !exists {
		return NPCAvatarSetMindsetsState{}, ErrNPCAvatarNotFound
	}
	statuses := make(map[npcmindset.ID]npcmindset.Status, len(npcMindsetIDs))
	for _, npcMindsetID := range npcMindsetIDs {
		status, registered, statusErr := npcmindset.EvolveNPCMindsetLifecycleStatus(npcMindsetID, events)
		if statusErr != nil {
			return NPCAvatarSetMindsetsState{}, statusErr
		}
		if registered {
			statuses[npcMindsetID] = status
		}
	}
	return NPCAvatarSetMindsetsState{NPCMindsetIDs: assigned, NPCMindsetStatuses: statuses}, nil
}

func EvolveNPCAvatarPublish(npcAvatarID ID, events []domain.RecordedEvent) (NPCAvatarPublishState, error) {
	status, err := existingStatus(npcAvatarID, events)
	return NPCAvatarPublishState{Status: status}, err
}

func EvolveNPCAvatarRetire(npcAvatarID ID, events []domain.RecordedEvent) (NPCAvatarRetireState, error) {
	status, err := existingStatus(npcAvatarID, events)
	return NPCAvatarRetireState{Status: status}, err
}

func EvolveNPCAvatarDelete(npcAvatarID ID, events []domain.RecordedEvent) (NPCAvatarDeleteState, error) {
	status, err := existingStatus(npcAvatarID, events)
	if err != nil {
		return NPCAvatarDeleteState{}, err
	}
	current, registered, err := evolveCurrentName(npcAvatarID, events)
	if err != nil {
		return NPCAvatarDeleteState{}, err
	}
	// 登録は NPC のアバターと名前を 1 回で保存するので、NPC のアバターがあれば名前もある
	if !registered {
		return NPCAvatarDeleteState{}, ErrInvalidNPCAvatarNameState
	}
	return NPCAvatarDeleteState{Status: status, Name: current}, nil
}

// ライフサイクルの状態。ほかのリソースの判断も、NPC のアバターが使えるかを読むのに使う（スターターセットに新しく割り当てる等）。
// 登録していない・削除したなら exists が false
func EvolveNPCAvatarLifecycleStatus(npcAvatarID ID, events []domain.RecordedEvent) (Status, bool, error) {
	var status Status
	registered, deleted := false, false
	tag := NPCAvatarLifecycleTag(npcAvatarID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidNPCAvatarState
		}
		switch recorded.Event.(type) {
		case *NPCAvatarRegisteredEvent:
			if registered {
				return "", false, ErrInvalidNPCAvatarState
			}
			status, registered = StatusDraft, true
		case *NPCAvatarPublishedEvent:
			if !registered {
				return "", false, ErrInvalidNPCAvatarState
			}
			next, _, err := status.Publish()
			if err != nil {
				return "", false, err
			}
			status = next
		case *NPCAvatarRetiredEvent:
			if !registered {
				return "", false, ErrInvalidNPCAvatarState
			}
			next, _, err := status.Retire()
			if err != nil {
				return "", false, err
			}
			status = next
		case *NPCAvatarDeletedEvent:
			if !registered {
				return "", false, ErrInvalidNPCAvatarState
			}
			deleted = true
		default:
			return "", false, ErrInvalidNPCAvatarState
		}
	}
	return status, registered && !deleted, nil
}

func existingStatus(npcAvatarID ID, events []domain.RecordedEvent) (Status, error) {
	status, exists, err := EvolveNPCAvatarLifecycleStatus(npcAvatarID, events)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrNPCAvatarNotFound
	}
	return status, nil
}

// 使うデッキのタグを持つイベントを順に当てて、今の一覧を作る。登録していない・削除したなら exists が false。
// 一覧は写して持つ（イベントのスライスと同じ配列を持つと、片方を書き換えたときにもう片方も変わるため）
func evolveDecks(npcAvatarID ID, events []domain.RecordedEvent) ([]npcdeck.ID, bool, error) {
	var assigned []npcdeck.ID
	registered, deleted := false, false
	tag := NPCAvatarDecksSpecTag(npcAvatarID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidNPCAvatarState
		}
		switch e := recorded.Event.(type) {
		case *NPCAvatarRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			registered = true
		case *NPCAvatarDecksUnassignedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id npcdeck.ID) bool { return slices.Contains(e.NPCDeckIDs, id) },
			)
		case *NPCAvatarDecksAssignedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			assigned = append(slices.Clone(assigned), e.NPCDeckIDs...)
		case *NPCAvatarDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidNPCAvatarState
		}
	}
	return assigned, registered && !deleted, nil
}

// 使う思考パターンのタグを持つイベントを順に当てる。持ち方は evolveDecks と同じ
func evolveMindsets(npcAvatarID ID, events []domain.RecordedEvent) ([]npcmindset.ID, bool, error) {
	var assigned []npcmindset.ID
	registered, deleted := false, false
	tag := NPCAvatarMindsetsSpecTag(npcAvatarID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return nil, false, ErrInvalidNPCAvatarState
		}
		switch e := recorded.Event.(type) {
		case *NPCAvatarRegisteredEvent:
			if registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			registered = true
		case *NPCAvatarMindsetsUnassignedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id npcmindset.ID) bool { return slices.Contains(e.NPCMindsetIDs, id) },
			)
		case *NPCAvatarMindsetsAssignedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			assigned = append(slices.Clone(assigned), e.NPCMindsetIDs...)
		case *NPCAvatarDeletedEvent:
			if !registered {
				return nil, false, ErrInvalidNPCAvatarState
			}
			deleted = true
		default:
			return nil, false, ErrInvalidNPCAvatarState
		}
	}
	return assigned, registered && !deleted, nil
}
