package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名簿に無い（登録していない・削除した）配布デッキは、無い配布デッキ
func EvolveGrantDeckRename(grantDeckID ID, name Name, events []domain.RecordedEvent) (GrantDeckRenameState, error) {
	current, registered, err := evolveCurrentName(grantDeckID, events)
	if err != nil {
		return GrantDeckRenameState{}, err
	}
	if !registered {
		return GrantDeckRenameState{}, ErrGrantDeckNotFound
	}
	user, used, err := evolveNameUse(name, events)
	if err != nil {
		return GrantDeckRenameState{}, err
	}
	return GrantDeckRenameState{Current: current, NameUser: user, NameUsed: used}, nil
}

// 1 つの配布デッキの今の名前。持ち主のタグを持つイベントだけを当てる。登録していない・削除したなら registered が false
func evolveCurrentName(grantDeckID ID, events []domain.RecordedEvent) (Name, bool, error) {
	var current Name
	registered, deleted := false, false
	tag := GrantDeckNameOwnerTag(grantDeckID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidGrantDeckNameState
		}
		switch e := recorded.Event.(type) {
		case *GrantDeckNameRegisteredEvent:
			// 1 つに名前の登録は 1 回だけ
			if registered {
				return "", false, ErrInvalidGrantDeckNameState
			}
			current, registered = e.Name, true
		case *GrantDeckNameChangedEvent:
			if !registered {
				return "", false, ErrInvalidGrantDeckNameState
			}
			current = e.Name
		case *GrantDeckDeletedEvent:
			if !registered {
				return "", false, ErrInvalidGrantDeckNameState
			}
			deleted = true
		default:
			return "", false, ErrInvalidGrantDeckNameState
		}
	}
	return current, registered && !deleted, nil
}

// 1 つの名前を今使っている配布デッキ。名前のタグを持つイベントだけを当てる
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := GrantDeckNameTag(name)
	use := func(grantDeckID ID) error {
		// 名簿の判定を通らずに、ほかの配布デッキが使っている名前が入るのは、壊れた記録
		if used && user != grantDeckID {
			return ErrInvalidGrantDeckNameState
		}
		user, used = grantDeckID, true
		return nil
	}
	release := func(grantDeckID ID) {
		if used && user == grantDeckID {
			used = false
		}
	}
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *GrantDeckNameRegisteredEvent:
			if err := use(e.GrantDeckID); err != nil {
				return user, false, err
			}
		case *GrantDeckNameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、使っている配布デッキが変わらない
			if GrantDeckNameTag(e.PreviousName) == tag {
				release(e.GrantDeckID)
			}
			if GrantDeckNameTag(e.Name) == tag {
				if err := use(e.GrantDeckID); err != nil {
					return user, false, err
				}
			}
		case *GrantDeckDeletedEvent:
			release(e.GrantDeckID)
		default:
			return user, false, ErrInvalidGrantDeckNameState
		}
	}
	return user, used, nil
}
