package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無いため。grantDeckID・name は Load で読んだタグ（イベントが無くても、そのタグを版 0 で
// Save に渡すため）。読んだイベントのうち、名簿のイベント（持ち主のタグを持つもの）だけを集める
func EvolveGrantDeckName(grantDeckID ID, name Name, events []domain.RecordedEvent) (GrantDeckNameState, error) {
	nameTag := GrantDeckNameTag(name)
	return evolveName(grantDeckID, &nameTag, events)
}

// 名前のタグを読まず、配布デッキの持ち主のタグだけで読んだときの名簿（削除で今の名前を手放すときに使う。今の名前はここで分かるので、
// 前もって名前のタグを読めない）
func EvolveGrantDeckNameOwner(grantDeckID ID, events []domain.RecordedEvent) (GrantDeckNameState, error) {
	return evolveName(grantDeckID, nil, events)
}

// nameTag は読んだ名前のタグ。読んでいなければ nil（使っている配布デッキは数えない）
func evolveName(grantDeckID ID, nameTag *domain.Tag, events []domain.RecordedEvent) (GrantDeckNameState, error) {
	state := GrantDeckNameState{Versions: domain.NewVersions(GrantDeckNameOwnerTag(grantDeckID))}
	if nameTag != nil {
		state.Versions[*nameTag] = 0
	}
	reads := func(name Name) bool {
		return nameTag != nil && GrantDeckNameTag(name) == *nameTag
	}
	// 今の名前のタグの版は、読んだ配布デッキがその名前を得たイベントに付いた版（card.EvolveCardName と同じ理由で最後の版になる）
	var currentVersion int64
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, grantDeckNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *GrantDeckNameRegisteredEvent:
			if e.GrantDeckID == grantDeckID {
				// 1 つに名前の登録は 1 回だけ（削除した後にも登録しない）
				if state.Registered || state.Position != 0 {
					return GrantDeckNameState{}, ErrInvalidGrantDeckNameState
				}
				state.Current, state.Registered, state.Position = e.Name, true, recorded.Position
				currentVersion = versionOf(recorded.Tags, GrantDeckNameTag(e.Name))
			}
			if reads(e.Name) {
				if err := state.use(e.GrantDeckID); err != nil {
					return GrantDeckNameState{}, err
				}
			}
		case *GrantDeckNameChangedEvent:
			if e.GrantDeckID == grantDeckID {
				if !state.Registered {
					return GrantDeckNameState{}, ErrInvalidGrantDeckNameState
				}
				state.Current, state.Position = e.Name, recorded.Position
				currentVersion = versionOf(recorded.Tags, GrantDeckNameTag(e.Name))
			}
			if reads(e.PreviousName) {
				state.release(e.GrantDeckID)
			}
			if reads(e.Name) {
				if err := state.use(e.GrantDeckID); err != nil {
					return GrantDeckNameState{}, err
				}
			}
		case *GrantDeckDeletedEvent:
			if e.GrantDeckID == grantDeckID {
				if !state.Registered {
					return GrantDeckNameState{}, ErrInvalidGrantDeckNameState
				}
				state.Current, state.Registered, state.Position = "", false, recorded.Position
			}
			if reads(e.Name) {
				state.release(e.GrantDeckID)
			}
		default:
			return GrantDeckNameState{}, ErrInvalidGrantDeckNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	// 読んだ名前と今の名前が同じタグなら、読んだ版のほうを使う（その名前のイベントをすべて読んでいるため）
	if currentTag := GrantDeckNameTag(state.Current); state.Registered && (nameTag == nil || currentTag != *nameTag) {
		state.Versions[currentTag] = currentVersion
	}
	return state, nil
}

// 名簿の判定を通らずに、ほかの配布デッキが使っている名前が入るのは、壊れた記録
func (s *GrantDeckNameState) use(grantDeckID ID) error {
	if s.Used && s.User != grantDeckID {
		return ErrInvalidGrantDeckNameState
	}
	s.User, s.Used = grantDeckID, true
	return nil
}

func (s *GrantDeckNameState) release(grantDeckID ID) {
	if s.Used && s.User == grantDeckID {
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
