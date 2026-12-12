package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無いため。cardID・name は Load で読んだタグ（イベントが無くても、そのタグを版 0 で Save に渡すため）。
// 読んだイベントのうち、名簿のイベントだけを集める（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveCardName(cardID ID, name Name, events []domain.RecordedEvent) (CardNameState, error) {
	nameTag := CardNameTag(name)
	state := CardNameState{Versions: domain.NewVersions(CardNameOwnerTag(cardID), nameTag)}
	// 今の名前のタグの版は、読んだカードがその名前を得たイベントに付いた版。そのカードが持っている間は、ほかの誰もその名前のタグを書けない
	// （登録も変更も使われている名前を断る）ので、それが最後の版になる。ほかが書いていても、保存のときに衝突して安全な側に倒れる
	var currentVersion int64
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, cardNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *CardNameRegisteredEvent:
			if e.CardID == cardID {
				// 1 枚に名前の登録は 1 回だけ
				if state.Registered {
					return CardNameState{}, ErrInvalidCardNameState
				}
				state.Current, state.Registered, state.Position = e.Name, true, recorded.Position
				currentVersion = versionOf(recorded.Tags, CardNameTag(e.Name))
			}
			if CardNameTag(e.Name) == nameTag {
				if err := state.use(e.CardID); err != nil {
					return CardNameState{}, err
				}
			}
		case *CardNameChangedEvent:
			if e.CardID == cardID {
				if !state.Registered {
					return CardNameState{}, ErrInvalidCardNameState
				}
				state.Current, state.Position = e.Name, recorded.Position
				currentVersion = versionOf(recorded.Tags, CardNameTag(e.Name))
			}
			if CardNameTag(e.PreviousName) == nameTag && state.Used && state.User == e.CardID {
				state.Used = false
			}
			if CardNameTag(e.Name) == nameTag {
				if err := state.use(e.CardID); err != nil {
					return CardNameState{}, err
				}
			}
		default:
			return CardNameState{}, ErrInvalidCardNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	// 読んだ名前と今の名前が同じタグなら、読んだ版のほうを使う（その名前のイベントをすべて読んでいるため）
	if currentTag := CardNameTag(state.Current); state.Registered && currentTag != nameTag {
		state.Versions[currentTag] = currentVersion
	}
	return state, nil
}

// 名簿の判定を通らずに、ほかのカードが使っている名前が入るのは、壊れた記録
func (s *CardNameState) use(cardID ID) error {
	if s.Used && s.User != cardID {
		return ErrInvalidCardNameState
	}
	s.User, s.Used = cardID, true
	return nil
}

func versionOf(tags []domain.RecordedTag, tag domain.Tag) int64 {
	for _, recorded := range tags {
		if recorded.Tag == tag {
			return recorded.Version
		}
	}
	return 0
}
