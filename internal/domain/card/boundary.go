package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func registrationTags(cardID ID, name Name) []domain.Tag {
	return []domain.Tag{
		CardSpecTag(cardID), CardLifecycleTag(cardID), CardNameTag(name), CardNameOwnerTag(cardID),
	}
}

// 公開・使用不可はライフサイクルのタグだけに書く（性能の変更と衝突させず、互いの revision も古くしない。core#223）
func lifecycleBoundary[S any](
	cardID ID, evolve func(ID, []domain.RecordedEvent) (S, error),
) domain.Boundary[S] {
	return domain.NewBoundary(
		[]domain.Tag{CardLifecycleTag(cardID)}, nil,
		func(events []domain.RecordedEvent) (S, error) {
			return evolve(cardID, events)
		},
	)
}

// 性能を変える操作は、性能のタグだけに書く
func specBoundary[S any](
	cardID ID, evolve func(ID, []domain.RecordedEvent) (S, error),
) domain.Boundary[S] {
	return domain.NewBoundary(
		[]domain.Tag{CardSpecTag(cardID)}, nil,
		func(events []domain.RecordedEvent) (S, error) {
			return evolve(cardID, events)
		},
	)
}
