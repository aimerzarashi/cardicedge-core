package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名簿に無い（登録していない・削除した）ボードは、無いボード
func EvolveBoardRename(boardID ID, name Name, events []domain.RecordedEvent) (BoardRenameState, error) {
	current, registered, err := evolveCurrentName(boardID, events)
	if err != nil {
		return BoardRenameState{}, err
	}
	if !registered {
		return BoardRenameState{}, ErrBoardNotFound
	}
	user, used, err := evolveNameUse(name, events)
	if err != nil {
		return BoardRenameState{}, err
	}
	return BoardRenameState{Current: current, NameUser: user, NameUsed: used}, nil
}

// 1 つのボードの今の名前。持ち主のタグを持つイベントだけを当てる。登録していない・削除したなら registered が false
func evolveCurrentName(boardID ID, events []domain.RecordedEvent) (Name, bool, error) {
	var current Name
	registered, deleted := false, false
	tag := BoardNameOwnerTag(boardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if deleted {
			return "", false, ErrInvalidBoardNameState
		}
		switch e := recorded.Event.(type) {
		case *BoardNameRegisteredEvent:
			// 1 つに名前の登録は 1 回だけ
			if registered {
				return "", false, ErrInvalidBoardNameState
			}
			current, registered = e.Name, true
		case *BoardNameChangedEvent:
			if !registered {
				return "", false, ErrInvalidBoardNameState
			}
			current = e.Name
		case *BoardDeletedEvent:
			if !registered {
				return "", false, ErrInvalidBoardNameState
			}
			deleted = true
		default:
			return "", false, ErrInvalidBoardNameState
		}
	}
	return current, registered && !deleted, nil
}

// 1 つの名前を今使っているボード。名前のタグを持つイベントだけを当てる
func evolveNameUse(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := BoardNameTag(name)
	use := func(boardID ID) error {
		// 名簿の判定を通らずに、ほかのボードが使っている名前が入るのは、壊れた記録
		if used && user != boardID {
			return ErrInvalidBoardNameState
		}
		user, used = boardID, true
		return nil
	}
	release := func(boardID ID) {
		if used && user == boardID {
			used = false
		}
	}
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *BoardNameRegisteredEvent:
			if err := use(e.BoardID); err != nil {
				return user, false, err
			}
		case *BoardNameChangedEvent:
			// 書き方だけを変えた（同じタグの）変更は、使っているボードが変わらない
			if BoardNameTag(e.PreviousName) == tag {
				release(e.BoardID)
			}
			if BoardNameTag(e.Name) == tag {
				if err := use(e.BoardID); err != nil {
					return user, false, err
				}
			}
		case *BoardDeletedEvent:
			release(e.BoardID)
		default:
			return user, false, ErrInvalidBoardNameState
		}
	}
	return user, used, nil
}
