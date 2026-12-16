package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名簿に無い（登録していない・削除した）スターターセットは、無いスターターセット
func EvolveStarterSetRename(starterSetID ID, name Name, events []domain.RecordedEvent) (StarterSetRenameState, error) {
	current, registered, err := evolveCurrentName(starterSetID, events)
	if err != nil {
		return StarterSetRenameState{}, err
	}
	if !registered {
		return StarterSetRenameState{}, ErrStarterSetNotFound
	}
	user, used, err := evolveNameUse(name, events)
	if err != nil {
		return StarterSetRenameState{}, err
	}
	return StarterSetRenameState{Current: current, NameUser: user, NameUsed: used}, nil
}

// 1 つのスターターセットの今の名前。持ち主のタグを持つイベントだけを当てる。登録していない・削除したなら registered が false
func evolveCurrentName(starterSetID ID, events []domain.RecordedEvent) (Name, bool, error) {
	var current Name
	registered, deleted := false, false
	tag := StarterSetNameOwnerTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidStarterSetNameState
		}
		switch e := recorded.Event.(type) {
		case *StarterSetNameRegisteredEvent:
			// 1 つに名前の登録は 1 回だけ
			if registered {
				return "", false, ErrInvalidStarterSetNameState
			}
			current, registered = e.Name, true
		case *StarterSetNameChangedEvent:
			if !registered {
				return "", false, ErrInvalidStarterSetNameState
			}
			current = e.Name
		case *StarterSetDeletedEvent:
			if !registered {
				return "", false, ErrInvalidStarterSetNameState
			}
			deleted = true
		default:
			return "", false, ErrInvalidStarterSetNameState
		}
	}
	return current, registered && !deleted, nil
}

// 1 つの名前を今使っているスターターセット。名前のタグを持つイベントだけを当てる
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := StarterSetNameTag(name)
	use := func(starterSetID ID) error {
		// 名簿の判定を通らずに、ほかのスターターセットが使っている名前が入るのは、壊れた記録
		if used && user != starterSetID {
			return ErrInvalidStarterSetNameState
		}
		user, used = starterSetID, true
		return nil
	}
	release := func(starterSetID ID) {
		if used && user == starterSetID {
			used = false
		}
	}
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *StarterSetNameRegisteredEvent:
			if err := use(e.StarterSetID); err != nil {
				return user, false, err
			}
		case *StarterSetNameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、使っているスターターセットが変わらない
			if StarterSetNameTag(e.PreviousName) == tag {
				release(e.StarterSetID)
			}
			if StarterSetNameTag(e.Name) == tag {
				if err := use(e.StarterSetID); err != nil {
					return user, false, err
				}
			}
		case *StarterSetDeletedEvent:
			release(e.StarterSetID)
		default:
			return user, false, ErrInvalidStarterSetNameState
		}
	}
	return user, used, nil
}
