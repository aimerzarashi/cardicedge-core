package npcdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名簿に無い（登録していない・削除した）NPC のデッキは、無い NPC のデッキ
func EvolveNPCDeckRename(npcDeckID ID, name Name, events []domain.RecordedEvent) (NPCDeckRenameState, error) {
	current, registered, err := evolveCurrentName(npcDeckID, events)
	if err != nil {
		return NPCDeckRenameState{}, err
	}
	if !registered {
		return NPCDeckRenameState{}, ErrNPCDeckNotFound
	}
	user, used, err := evolveNameUse(name, events)
	if err != nil {
		return NPCDeckRenameState{}, err
	}
	return NPCDeckRenameState{Current: current, NameUser: user, NameUsed: used}, nil
}

// 1 つの NPC のデッキの今の名前。持ち主のタグを持つイベントだけを当てる。登録していない・削除したなら registered が false
func evolveCurrentName(npcDeckID ID, events []domain.RecordedEvent) (Name, bool, error) {
	var current Name
	registered, deleted := false, false
	tag := NPCDeckNameOwnerTag(npcDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidNPCDeckNameState
		}
		switch e := recorded.Event.(type) {
		case *NPCDeckNameRegisteredEvent:
			// 1 つに名前の登録は 1 回だけ
			if registered {
				return "", false, ErrInvalidNPCDeckNameState
			}
			current, registered = e.Name, true
		case *NPCDeckNameChangedEvent:
			if !registered {
				return "", false, ErrInvalidNPCDeckNameState
			}
			current = e.Name
		case *NPCDeckDeletedEvent:
			if !registered {
				return "", false, ErrInvalidNPCDeckNameState
			}
			deleted = true
		default:
			return "", false, ErrInvalidNPCDeckNameState
		}
	}
	return current, registered && !deleted, nil
}

// 1 つの名前を今使っている NPC のデッキ。名前のタグを持つイベントだけを当てる
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := NPCDeckNameTag(name)
	use := func(npcDeckID ID) error {
		// 名簿の判定を通らずに、ほかの NPC のデッキが使っている名前が入るのは、壊れた記録
		if used && user != npcDeckID {
			return ErrInvalidNPCDeckNameState
		}
		user, used = npcDeckID, true
		return nil
	}
	release := func(npcDeckID ID) {
		if used && user == npcDeckID {
			used = false
		}
	}
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NPCDeckNameRegisteredEvent:
			if err := use(e.NPCDeckID); err != nil {
				return user, false, err
			}
		case *NPCDeckNameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、使っている NPC のデッキが変わらない
			if NPCDeckNameTag(e.PreviousName) == tag {
				release(e.NPCDeckID)
			}
			if NPCDeckNameTag(e.Name) == tag {
				if err := use(e.NPCDeckID); err != nil {
					return user, false, err
				}
			}
		case *NPCDeckDeletedEvent:
			release(e.NPCDeckID)
		default:
			return user, false, ErrInvalidNPCDeckNameState
		}
	}
	return user, used, nil
}
