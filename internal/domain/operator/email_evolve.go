package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無く、最初のイベントが誰のものかも決まっていないため。
// loaded のうち、メールアドレスのタグと、それを持つイベントだけを集める
// （複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveOperatorEmail(loaded domain.Loaded) (OperatorEmailState, error) {
	state := OperatorEmailState{Users: map[Email]ID{}, Linked: map[Email]bool{}, Versions: domain.NewVersions()}
	for tag, version := range loaded.Versions {
		if tag.Type == operatorEmailTagType {
			state.Versions[tag] = version
		}
	}
	for _, event := range loaded.Events {
		if !domain.HasTagOfType(event, operatorEmailTagType) {
			continue
		}
		switch e := event.(type) {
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
	}
	return state, nil
}
