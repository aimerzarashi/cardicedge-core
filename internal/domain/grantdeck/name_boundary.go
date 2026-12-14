package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前を変える境界（card.CardRenameBoundary と同じ形）。書くタグは配布デッキの持ち主のタグと新しい名前のタグ。
// 前の名前のタグは読む前に分からないが、持ち主のタグで読んだイベントに付いた版から書く。
// 画面の revision と比べるのは、この配布デッキの名前のイベントだけ（新しい名前のタグには、ほかの配布デッキのイベントも並ぶため）
func GrantDeckRenameBoundary(grantDeckID ID, name Name) domain.Boundary[GrantDeckRenameState] {
	owner := []domain.Tag{GrantDeckNameOwnerTag(grantDeckID)}
	return domain.NewBoundary(
		[]domain.Tag{owner[0], GrantDeckNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (GrantDeckRenameState, error) {
			return EvolveGrantDeckRename(grantDeckID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(owner, events)
	})
}
