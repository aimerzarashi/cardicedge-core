package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無く、最初のイベントが誰のものかも決まっていないため。
// email は Load で読んだアドレス（イベントが無くても、そのタグを版 0 で Save に渡すため）。
// 読んだイベントのうち、メールアドレスのタグを持つものだけを集める（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveOperatorEmail(email Email, events []domain.RecordedEvent) (OperatorEmailState, error) {
	state := OperatorEmailState{Users: map[Email]ID{}, Linked: map[Email]bool{}, Versions: domain.NewVersions(OperatorEmailTag(email))}
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, operatorEmailTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *OperatorEmailRegisteredEvent:
			// 名簿の判定を通らずに同じアドレスで 2 人目が入るのは、壊れた記録
			if _, used := state.Users[e.Email]; used {
				return OperatorEmailState{}, ErrInvalidOperatorEmailState
			}
			state.Users[e.Email] = e.OperatorID
		case *OperatorAccountLinkedEvent:
			// 名簿に載っていないアドレス・紐づけ済みのアドレスへの紐づけは、名簿の判定を通っていない壊れた記録
			if state.Users[e.Email] != e.OperatorID || state.Linked[e.Email] {
				return OperatorEmailState{}, ErrInvalidOperatorEmailState
			}
			state.Linked[e.Email] = true
		default:
			return OperatorEmailState{}, ErrInvalidOperatorEmailState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	return state, nil
}
