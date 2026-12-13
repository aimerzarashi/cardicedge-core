package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無いため。boardID・name は Load で読んだタグ（イベントが無くても、そのタグを版 0 で
// Save に渡すため）。読んだイベントのうち、名簿のイベント（持ち主のタグを持つもの）だけを集める
func EvolveBoardName(boardID ID, name Name, events []domain.RecordedEvent) (BoardNameState, error) {
	nameTag := BoardNameTag(name)
	return evolveName(boardID, &nameTag, events)
}

// 名前のタグを読まず、ボードの持ち主のタグだけで読んだときの名簿（削除で今の名前を手放すときに使う。今の名前はここで分かるので、
// 前もって名前のタグを読めない）
func EvolveBoardNameOwner(boardID ID, events []domain.RecordedEvent) (BoardNameState, error) {
	return evolveName(boardID, nil, events)
}

// nameTag は読んだ名前のタグ。読んでいなければ nil（使っているボードは数えない）
func evolveName(boardID ID, nameTag *domain.Tag, events []domain.RecordedEvent) (BoardNameState, error) {
	state := BoardNameState{Versions: domain.NewVersions(BoardNameOwnerTag(boardID))}
	if nameTag != nil {
		state.Versions[*nameTag] = 0
	}
	reads := func(name Name) bool {
		return nameTag != nil && BoardNameTag(name) == *nameTag
	}
	// 今の名前のタグの版は、読んだボードがその名前を得たイベントに付いた版（card.EvolveCardName と同じ理由で最後の版になる）
	var currentVersion int64
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, boardNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *BoardNameRegisteredEvent:
			if e.BoardID == boardID {
				// 1 つに名前の登録は 1 回だけ（削除した後にも登録しない）
				if state.Registered || state.Position != 0 {
					return BoardNameState{}, ErrInvalidBoardNameState
				}
				state.Current, state.Registered, state.Position = e.Name, true, recorded.Position
				currentVersion = versionOf(recorded.Tags, BoardNameTag(e.Name))
			}
			if reads(e.Name) {
				if err := state.use(e.BoardID); err != nil {
					return BoardNameState{}, err
				}
			}
		case *BoardNameChangedEvent:
			if e.BoardID == boardID {
				if !state.Registered {
					return BoardNameState{}, ErrInvalidBoardNameState
				}
				state.Current, state.Position = e.Name, recorded.Position
				currentVersion = versionOf(recorded.Tags, BoardNameTag(e.Name))
			}
			if reads(e.PreviousName) {
				state.release(e.BoardID)
			}
			if reads(e.Name) {
				if err := state.use(e.BoardID); err != nil {
					return BoardNameState{}, err
				}
			}
		case *BoardDeletedEvent:
			if e.BoardID == boardID {
				if !state.Registered {
					return BoardNameState{}, ErrInvalidBoardNameState
				}
				state.Current, state.Registered, state.Position = "", false, recorded.Position
			}
			if reads(e.Name) {
				state.release(e.BoardID)
			}
		default:
			return BoardNameState{}, ErrInvalidBoardNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	// 読んだ名前と今の名前が同じタグなら、読んだ版のほうを使う（その名前のイベントをすべて読んでいるため）
	if currentTag := BoardNameTag(state.Current); state.Registered && (nameTag == nil || currentTag != *nameTag) {
		state.Versions[currentTag] = currentVersion
	}
	return state, nil
}

// 名簿の判定を通らずに、ほかのボードが使っている名前が入るのは、壊れた記録
func (s *BoardNameState) use(boardID ID) error {
	if s.Used && s.User != boardID {
		return ErrInvalidBoardNameState
	}
	s.User, s.Used = boardID, true
	return nil
}

func (s *BoardNameState) release(boardID ID) {
	if s.Used && s.User == boardID {
		s.Used = false
	}
}

func versionOf(tags []domain.RecordedTag, tag domain.Tag) int64 {
	for _, recorded := range tags {
		if recorded.Tag == tag {
			return recorded.Version
		}
	}
	return 0
}
