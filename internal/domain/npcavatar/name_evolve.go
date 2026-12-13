package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無いため。npcAvatarID・name は Load で読んだタグ（イベントが無くても、そのタグを版 0 で
// Save に渡すため）。読んだイベントのうち、名簿のイベント（持ち主のタグを持つもの）だけを集める
func EvolveNPCAvatarName(npcAvatarID ID, name Name, events []domain.RecordedEvent) (NPCAvatarNameState, error) {
	nameTag := NPCAvatarNameTag(name)
	return evolveName(npcAvatarID, &nameTag, events)
}

// 名前のタグを読まず、NPC のアバターの持ち主のタグだけで読んだときの名簿（削除で今の名前を手放すときに使う。今の名前はここで分かるので、
// 前もって名前のタグを読めない）
func EvolveNPCAvatarNameOwner(npcAvatarID ID, events []domain.RecordedEvent) (NPCAvatarNameState, error) {
	return evolveName(npcAvatarID, nil, events)
}

// nameTag は読んだ名前のタグ。読んでいなければ nil（使っている NPC のアバターは数えない）
func evolveName(npcAvatarID ID, nameTag *domain.Tag, events []domain.RecordedEvent) (NPCAvatarNameState, error) {
	state := NPCAvatarNameState{Versions: domain.NewVersions(NPCAvatarNameOwnerTag(npcAvatarID))}
	if nameTag != nil {
		state.Versions[*nameTag] = 0
	}
	reads := func(name Name) bool {
		return nameTag != nil && NPCAvatarNameTag(name) == *nameTag
	}
	// 今の名前のタグの版は、読んだ NPC のアバターがその名前を得たイベントに付いた版（card.EvolveCardName と同じ理由で最後の版になる）
	var currentVersion int64
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, npcAvatarNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NPCAvatarNameRegisteredEvent:
			if e.NPCAvatarID == npcAvatarID {
				// 1 つに名前の登録は 1 回だけ（削除した後にも登録しない）
				if state.Registered || state.Position != 0 {
					return NPCAvatarNameState{}, ErrInvalidNPCAvatarNameState
				}
				state.Current, state.Registered, state.Position = e.Name, true, recorded.Position
				currentVersion = versionOf(recorded.Tags, NPCAvatarNameTag(e.Name))
			}
			if reads(e.Name) {
				if err := state.use(e.NPCAvatarID); err != nil {
					return NPCAvatarNameState{}, err
				}
			}
		case *NPCAvatarNameChangedEvent:
			if e.NPCAvatarID == npcAvatarID {
				if !state.Registered {
					return NPCAvatarNameState{}, ErrInvalidNPCAvatarNameState
				}
				state.Current, state.Position = e.Name, recorded.Position
				currentVersion = versionOf(recorded.Tags, NPCAvatarNameTag(e.Name))
			}
			if reads(e.PreviousName) {
				state.release(e.NPCAvatarID)
			}
			if reads(e.Name) {
				if err := state.use(e.NPCAvatarID); err != nil {
					return NPCAvatarNameState{}, err
				}
			}
		case *NPCAvatarDeletedEvent:
			if e.NPCAvatarID == npcAvatarID {
				if !state.Registered {
					return NPCAvatarNameState{}, ErrInvalidNPCAvatarNameState
				}
				state.Current, state.Registered, state.Position = "", false, recorded.Position
			}
			if reads(e.Name) {
				state.release(e.NPCAvatarID)
			}
		default:
			return NPCAvatarNameState{}, ErrInvalidNPCAvatarNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	// 読んだ名前と今の名前が同じタグなら、読んだ版のほうを使う（その名前のイベントをすべて読んでいるため）
	if currentTag := NPCAvatarNameTag(state.Current); state.Registered && (nameTag == nil || currentTag != *nameTag) {
		state.Versions[currentTag] = currentVersion
	}
	return state, nil
}

// 名簿の判定を通らずに、ほかの NPC のアバターが使っている名前が入るのは、壊れた記録
func (s *NPCAvatarNameState) use(npcAvatarID ID) error {
	if s.Used && s.User != npcAvatarID {
		return ErrInvalidNPCAvatarNameState
	}
	s.User, s.Used = npcAvatarID, true
	return nil
}

func (s *NPCAvatarNameState) release(npcAvatarID ID) {
	if s.Used && s.User == npcAvatarID {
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
