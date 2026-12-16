package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名簿に無い（登録していない・削除した）NPC のアバターは、無い NPC のアバター
func EvolveNPCAvatarRename(npcAvatarID ID, name Name, events []domain.RecordedEvent) (NPCAvatarRenameState, error) {
	current, registered, err := evolveCurrentName(npcAvatarID, events)
	if err != nil {
		return NPCAvatarRenameState{}, err
	}
	if !registered {
		return NPCAvatarRenameState{}, ErrNPCAvatarNotFound
	}
	user, used, err := evolveNameUse(name, events)
	if err != nil {
		return NPCAvatarRenameState{}, err
	}
	return NPCAvatarRenameState{Current: current, NameUser: user, NameUsed: used}, nil
}

// 1 つの NPC のアバターの今の名前。持ち主のタグを持つイベントだけを当てる。登録していない・削除したなら registered が false
func evolveCurrentName(npcAvatarID ID, events []domain.RecordedEvent) (Name, bool, error) {
	var current Name
	registered, deleted := false, false
	tag := NPCAvatarNameOwnerTag(npcAvatarID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidNPCAvatarNameState
		}
		switch e := recorded.Event.(type) {
		case *NPCAvatarNameRegisteredEvent:
			// 1 つに名前の登録は 1 回だけ
			if registered {
				return "", false, ErrInvalidNPCAvatarNameState
			}
			current, registered = e.Name, true
		case *NPCAvatarNameChangedEvent:
			if !registered {
				return "", false, ErrInvalidNPCAvatarNameState
			}
			current = e.Name
		case *NPCAvatarDeletedEvent:
			if !registered {
				return "", false, ErrInvalidNPCAvatarNameState
			}
			deleted = true
		default:
			return "", false, ErrInvalidNPCAvatarNameState
		}
	}
	return current, registered && !deleted, nil
}

// 1 つの名前を今使っている NPC のアバター。名前のタグを持つイベントだけを当てる
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := NPCAvatarNameTag(name)
	use := func(npcAvatarID ID) error {
		// 名簿の判定を通らずに、ほかの NPC のアバターが使っている名前が入るのは、壊れた記録
		if used && user != npcAvatarID {
			return ErrInvalidNPCAvatarNameState
		}
		user, used = npcAvatarID, true
		return nil
	}
	release := func(npcAvatarID ID) {
		if used && user == npcAvatarID {
			used = false
		}
	}
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NPCAvatarNameRegisteredEvent:
			if err := use(e.NPCAvatarID); err != nil {
				return user, false, err
			}
		case *NPCAvatarNameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、使っている NPC のアバターが変わらない
			if NPCAvatarNameTag(e.PreviousName) == tag {
				release(e.NPCAvatarID)
			}
			if NPCAvatarNameTag(e.Name) == tag {
				if err := use(e.NPCAvatarID); err != nil {
					return user, false, err
				}
			}
		case *NPCAvatarDeletedEvent:
			release(e.NPCAvatarID)
		default:
			return user, false, ErrInvalidNPCAvatarNameState
		}
	}
	return user, used, nil
}
