package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 登録の境界。書くタグは発行した ID のタグとアドレスのタグで、ID は識別子を発行してから決まる。
// 発行したばかりの ID のタグにはイベントが無いので、版 0 から書く
func OperatorRegisterBoundary(operatorID ID, email Email) domain.Boundary[OperatorRegisterState] {
	return domain.NewBoundary(
		[]domain.Tag{OperatorLifecycleTag(operatorID), OperatorEmailTag(email)},
		nil,
		func(events []domain.RecordedEvent) (OperatorRegisterState, error) {
			return EvolveOperatorRegister(operatorID, email, events)
		},
	)
}
