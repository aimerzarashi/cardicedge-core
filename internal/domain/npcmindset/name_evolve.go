package npcmindset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無いため。npcMindsetID・name は Load で読んだタグ（イベントが無くても、そのタグを版 0 で
// Save に渡すため）。読んだイベントのうち、名簿のイベント（持ち主のタグを持つもの）だけを集める
func EvolveNPCMindsetName(npcMindsetID ID, name Name, events []domain.RecordedEvent) (NPCMindsetNameState, error) {
	nameTag := NPCMindsetNameTag(name)
	return evolveName(npcMindsetID, &nameTag, events)
}

// 名前のタグを読まず、思考パターンの持ち主のタグだけで読んだときの名簿（削除で今の名前を手放すときに使う。今の名前はここで分かるので、
// 前もって名前のタグを読めない）
func EvolveNPCMindsetNameOwner(npcMindsetID ID, events []domain.RecordedEvent) (NPCMindsetNameState, error) {
	return evolveName(npcMindsetID, nil, events)
}

// nameTag は読んだ名前のタグ。読んでいなければ nil（使っている思考パターンは数えない）
func evolveName(npcMindsetID ID, nameTag *domain.Tag, events []domain.RecordedEvent) (NPCMindsetNameState, error) {
	state := NPCMindsetNameState{Versions: domain.NewVersions(NPCMindsetNameOwnerTag(npcMindsetID))}
	if nameTag != nil {
		state.Versions[*nameTag] = 0
	}
	reads := func(name Name) bool {
		return nameTag != nil && NPCMindsetNameTag(name) == *nameTag
	}
	// 今の名前のタグの版は、読んだ思考パターンがその名前を得たイベントに付いた版（card.EvolveCardName と同じ理由で最後の版になる）
	var currentVersion int64
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, npcMindsetNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NPCMindsetNameRegisteredEvent:
			if e.NPCMindsetID == npcMindsetID {
				// 1 つに名前の登録は 1 回だけ（削除した後にも登録しない）
				if state.Registered || state.Position != 0 {
					return NPCMindsetNameState{}, ErrInvalidNPCMindsetNameState
				}
				state.Current, state.Registered, state.Position = e.Name, true, recorded.Position
				currentVersion = versionOf(recorded.Tags, NPCMindsetNameTag(e.Name))
			}
			if reads(e.Name) {
				if err := state.use(e.NPCMindsetID); err != nil {
					return NPCMindsetNameState{}, err
				}
			}
		case *NPCMindsetNameChangedEvent:
			if e.NPCMindsetID == npcMindsetID {
				if !state.Registered {
					return NPCMindsetNameState{}, ErrInvalidNPCMindsetNameState
				}
				state.Current, state.Position = e.Name, recorded.Position
				currentVersion = versionOf(recorded.Tags, NPCMindsetNameTag(e.Name))
			}
			if reads(e.PreviousName) {
				state.release(e.NPCMindsetID)
			}
			if reads(e.Name) {
				if err := state.use(e.NPCMindsetID); err != nil {
					return NPCMindsetNameState{}, err
				}
			}
		case *NPCMindsetDeletedEvent:
			if e.NPCMindsetID == npcMindsetID {
				if !state.Registered {
					return NPCMindsetNameState{}, ErrInvalidNPCMindsetNameState
				}
				state.Current, state.Registered, state.Position = "", false, recorded.Position
			}
			if reads(e.Name) {
				state.release(e.NPCMindsetID)
			}
		default:
			return NPCMindsetNameState{}, ErrInvalidNPCMindsetNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	// 読んだ名前と今の名前が同じタグなら、読んだ版のほうを使う（その名前のイベントをすべて読んでいるため）
	if currentTag := NPCMindsetNameTag(state.Current); state.Registered && (nameTag == nil || currentTag != *nameTag) {
		state.Versions[currentTag] = currentVersion
	}
	return state, nil
}

// 名簿の判定を通らずに、ほかの思考パターンが使っている名前が入るのは、壊れた記録
func (s *NPCMindsetNameState) use(npcMindsetID ID) error {
	if s.Used && s.User != npcMindsetID {
		return ErrInvalidNPCMindsetNameState
	}
	s.User, s.Used = npcMindsetID, true
	return nil
}

func (s *NPCMindsetNameState) release(npcMindsetID ID) {
	if s.Used && s.User == npcMindsetID {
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
