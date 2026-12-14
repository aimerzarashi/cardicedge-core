package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 読んだイベントのうち、そのアドレスのタグを持つものだけを当てる（境界は複数のタグを 1 回で読み、ほかのリソースのイベントも並ぶため）
func evolveEmailRoster(email Email, events []domain.RecordedEvent) (emailRoster, error) {
	tag := OperatorEmailTag(email)
	var roster emailRoster
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *OperatorEmailRegisteredEvent:
			// 名簿の判定を通らずに同じアドレスで 2 人目が入るのは、壊れた記録
			if roster.registered {
				return emailRoster{}, ErrInvalidOperatorEmailState
			}
			roster = emailRoster{user: e.OperatorID, registered: true}
		case *OperatorAccountLinkedEvent:
			// 名簿に載っていないアドレス・紐づけ済みのアドレスへの紐づけは、名簿の判定を通っていない壊れた記録
			if !roster.registered || roster.user != e.OperatorID || roster.linked {
				return emailRoster{}, ErrInvalidOperatorEmailState
			}
			roster.linked = true
		default:
			return emailRoster{}, ErrInvalidOperatorEmailState
		}
	}
	return roster, nil
}
