package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無いため。starterSetID・name は Load で読んだタグ（イベントが無くても、そのタグを版 0 で
// Save に渡すため）。読んだイベントのうち、名簿のイベント（持ち主のタグを持つもの）だけを集める
func EvolveStarterSetName(starterSetID ID, name Name, events []domain.RecordedEvent) (StarterSetNameState, error) {
	nameTag := StarterSetNameTag(name)
	return evolveName(starterSetID, &nameTag, events)
}

// 名前のタグを読まず、スターターセットの持ち主のタグだけで読んだときの名簿（削除で今の名前を手放すときに使う。今の名前はここで分かるので、
// 前もって名前のタグを読めない）
func EvolveStarterSetNameOwner(starterSetID ID, events []domain.RecordedEvent) (StarterSetNameState, error) {
	return evolveName(starterSetID, nil, events)
}

// nameTag は読んだ名前のタグ。読んでいなければ nil（使っているスターターセットは数えない）
func evolveName(starterSetID ID, nameTag *domain.Tag, events []domain.RecordedEvent) (StarterSetNameState, error) {
	state := StarterSetNameState{Versions: domain.NewVersions(StarterSetNameOwnerTag(starterSetID))}
	if nameTag != nil {
		state.Versions[*nameTag] = 0
	}
	reads := func(name Name) bool {
		return nameTag != nil && StarterSetNameTag(name) == *nameTag
	}
	// 今の名前のタグの版は、読んだスターターセットがその名前を得たイベントに付いた版（card.EvolveCardName と同じ理由で最後の版になる）
	var currentVersion int64
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, starterSetNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *StarterSetNameRegisteredEvent:
			if e.StarterSetID == starterSetID {
				// 1 つに名前の登録は 1 回だけ（削除した後にも登録しない）
				if state.Registered || state.Position != 0 {
					return StarterSetNameState{}, ErrInvalidStarterSetNameState
				}
				state.Current, state.Registered, state.Position = e.Name, true, recorded.Position
				currentVersion = versionOf(recorded.Tags, StarterSetNameTag(e.Name))
			}
			if reads(e.Name) {
				if err := state.use(e.StarterSetID); err != nil {
					return StarterSetNameState{}, err
				}
			}
		case *StarterSetNameChangedEvent:
			if e.StarterSetID == starterSetID {
				if !state.Registered {
					return StarterSetNameState{}, ErrInvalidStarterSetNameState
				}
				state.Current, state.Position = e.Name, recorded.Position
				currentVersion = versionOf(recorded.Tags, StarterSetNameTag(e.Name))
			}
			if reads(e.PreviousName) {
				state.release(e.StarterSetID)
			}
			if reads(e.Name) {
				if err := state.use(e.StarterSetID); err != nil {
					return StarterSetNameState{}, err
				}
			}
		case *StarterSetDeletedEvent:
			if e.StarterSetID == starterSetID {
				if !state.Registered {
					return StarterSetNameState{}, ErrInvalidStarterSetNameState
				}
				state.Current, state.Registered, state.Position = "", false, recorded.Position
			}
			if reads(e.Name) {
				state.release(e.StarterSetID)
			}
		default:
			return StarterSetNameState{}, ErrInvalidStarterSetNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	// 読んだ名前と今の名前が同じタグなら、読んだ版のほうを使う（その名前のイベントをすべて読んでいるため）
	if currentTag := StarterSetNameTag(state.Current); state.Registered && (nameTag == nil || currentTag != *nameTag) {
		state.Versions[currentTag] = currentVersion
	}
	return state, nil
}

// 名簿の判定を通らずに、ほかのスターターセットが使っている名前が入るのは、壊れた記録
func (s *StarterSetNameState) use(starterSetID ID) error {
	if s.Used && s.User != starterSetID {
		return ErrInvalidStarterSetNameState
	}
	s.User, s.Used = starterSetID, true
	return nil
}

func (s *StarterSetNameState) release(starterSetID ID) {
	if s.Used && s.User == starterSetID {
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
