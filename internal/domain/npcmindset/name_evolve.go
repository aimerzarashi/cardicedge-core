package npcmindset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名簿に無い（登録していない・削除した）思考パターンは、無い思考パターン
func EvolveNPCMindsetRename(npcMindsetID ID, name Name, events []domain.RecordedEvent) (NPCMindsetRenameState, error) {
	current, registered, err := evolveCurrentName(npcMindsetID, events)
	if err != nil {
		return NPCMindsetRenameState{}, err
	}
	if !registered {
		return NPCMindsetRenameState{}, ErrNPCMindsetNotFound
	}
	user, used, err := evolveNameUse(name, events)
	if err != nil {
		return NPCMindsetRenameState{}, err
	}
	return NPCMindsetRenameState{Current: current, NameUser: user, NameUsed: used}, nil
}

// 1 つの思考パターンの今の名前。持ち主のタグを持つイベントだけを当てる。登録していない・削除したなら registered が false
func evolveCurrentName(npcMindsetID ID, events []domain.RecordedEvent) (Name, bool, error) {
	var current Name
	registered, deleted := false, false
	tag := NPCMindsetNameOwnerTag(npcMindsetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidNPCMindsetNameState
		}
		switch e := recorded.Event.(type) {
		case *NPCMindsetNameRegisteredEvent:
			// 1 つに名前の登録は 1 回だけ
			if registered {
				return "", false, ErrInvalidNPCMindsetNameState
			}
			current, registered = e.Name, true
		case *NPCMindsetNameChangedEvent:
			if !registered {
				return "", false, ErrInvalidNPCMindsetNameState
			}
			current = e.Name
		case *NPCMindsetDeletedEvent:
			if !registered {
				return "", false, ErrInvalidNPCMindsetNameState
			}
			deleted = true
		default:
			return "", false, ErrInvalidNPCMindsetNameState
		}
	}
	return current, registered && !deleted, nil
}

// 1 つの名前を今使っている思考パターン。名前のタグを持つイベントだけを当てる
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := NPCMindsetNameTag(name)
	use := func(npcMindsetID ID) error {
		// 名簿の判定を通らずに、ほかの思考パターンが使っている名前が入るのは、壊れた記録
		if used && user != npcMindsetID {
			return ErrInvalidNPCMindsetNameState
		}
		user, used = npcMindsetID, true
		return nil
	}
	release := func(npcMindsetID ID) {
		if used && user == npcMindsetID {
			used = false
		}
	}
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NPCMindsetNameRegisteredEvent:
			if err := use(e.NPCMindsetID); err != nil {
				return user, false, err
			}
		case *NPCMindsetNameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、使っている思考パターンが変わらない
			if NPCMindsetNameTag(e.PreviousName) == tag {
				release(e.NPCMindsetID)
			}
			if NPCMindsetNameTag(e.Name) == tag {
				if err := use(e.NPCMindsetID); err != nil {
					return user, false, err
				}
			}
		case *NPCMindsetDeletedEvent:
			release(e.NPCMindsetID)
		default:
			return user, false, ErrInvalidNPCMindsetNameState
		}
	}
	return user, used, nil
}
