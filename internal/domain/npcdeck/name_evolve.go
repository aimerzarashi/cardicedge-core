package npcdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無いため。npcDeckID・name は Load で読んだタグ（イベントが無くても、そのタグを版 0 で
// Save に渡すため）。読んだイベントのうち、名簿のイベント（持ち主のタグを持つもの）だけを集める
func EvolveNPCDeckName(npcDeckID ID, name Name, events []domain.RecordedEvent) (NPCDeckNameState, error) {
	nameTag := NPCDeckNameTag(name)
	return evolveName(npcDeckID, &nameTag, events)
}

// 名前のタグを読まず、NPC のデッキの持ち主のタグだけで読んだときの名簿（削除で今の名前を手放すときに使う。今の名前はここで分かるので、
// 前もって名前のタグを読めない）
func EvolveNPCDeckNameOwner(npcDeckID ID, events []domain.RecordedEvent) (NPCDeckNameState, error) {
	return evolveName(npcDeckID, nil, events)
}

// nameTag は読んだ名前のタグ。読んでいなければ nil（使っているNPC のデッキは数えない）
func evolveName(npcDeckID ID, nameTag *domain.Tag, events []domain.RecordedEvent) (NPCDeckNameState, error) {
	state := NPCDeckNameState{Versions: domain.NewVersions(NPCDeckNameOwnerTag(npcDeckID))}
	if nameTag != nil {
		state.Versions[*nameTag] = 0
	}
	reads := func(name Name) bool {
		return nameTag != nil && NPCDeckNameTag(name) == *nameTag
	}
	// 今の名前のタグの版は、読んだNPC のデッキがその名前を得たイベントに付いた版（card.EvolveCardName と同じ理由で最後の版になる）
	var currentVersion int64
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, npcDeckNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *NPCDeckNameRegisteredEvent:
			if e.NPCDeckID == npcDeckID {
				// 1 つに名前の登録は 1 回だけ（削除した後にも登録しない）
				if state.Registered || state.Position != 0 {
					return NPCDeckNameState{}, ErrInvalidNPCDeckNameState
				}
				state.Current, state.Registered, state.Position = e.Name, true, recorded.Position
				currentVersion = versionOf(recorded.Tags, NPCDeckNameTag(e.Name))
			}
			if reads(e.Name) {
				if err := state.use(e.NPCDeckID); err != nil {
					return NPCDeckNameState{}, err
				}
			}
		case *NPCDeckNameChangedEvent:
			if e.NPCDeckID == npcDeckID {
				if !state.Registered {
					return NPCDeckNameState{}, ErrInvalidNPCDeckNameState
				}
				state.Current, state.Position = e.Name, recorded.Position
				currentVersion = versionOf(recorded.Tags, NPCDeckNameTag(e.Name))
			}
			if reads(e.PreviousName) {
				state.release(e.NPCDeckID)
			}
			if reads(e.Name) {
				if err := state.use(e.NPCDeckID); err != nil {
					return NPCDeckNameState{}, err
				}
			}
		case *NPCDeckDeletedEvent:
			if e.NPCDeckID == npcDeckID {
				if !state.Registered {
					return NPCDeckNameState{}, ErrInvalidNPCDeckNameState
				}
				state.Current, state.Registered, state.Position = "", false, recorded.Position
			}
			if reads(e.Name) {
				state.release(e.NPCDeckID)
			}
		default:
			return NPCDeckNameState{}, ErrInvalidNPCDeckNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	// 読んだ名前と今の名前が同じタグなら、読んだ版のほうを使う（その名前のイベントをすべて読んでいるため）
	if currentTag := NPCDeckNameTag(state.Current); state.Registered && (nameTag == nil || currentTag != *nameTag) {
		state.Versions[currentTag] = currentVersion
	}
	return state, nil
}

// 名簿の判定を通らずに、ほかのNPC のデッキが使っている名前が入るのは、壊れた記録
func (s *NPCDeckNameState) use(npcDeckID ID) error {
	if s.Used && s.User != npcDeckID {
		return ErrInvalidNPCDeckNameState
	}
	s.User, s.Used = npcDeckID, true
	return nil
}

func (s *NPCDeckNameState) release(npcDeckID ID) {
	if s.Used && s.User == npcDeckID {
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
