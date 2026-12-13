package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 紐づけの境界。紐づけのイベントは 2 つの名簿のタグを書くので、どちらも書くタグにする
// （アドレスを読むだけにすると、別のアカウントが同じアドレスに同時に紐づけられるため）
func OperatorAccountLinkBoundary(account Account, email Email) domain.Boundary[OperatorAccountLinkState] {
	return domain.NewBoundary(
		[]domain.Tag{OperatorAccountTag(account), OperatorEmailTag(email)},
		nil,
		func(events []domain.RecordedEvent) (OperatorAccountLinkState, error) {
			return EvolveOperatorAccountLink(account, email, events)
		},
	)
}
