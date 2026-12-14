package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前を変える境界（grantdeck.GrantDeckRenameBoundary と同じ形）。書くタグはボードの持ち主のタグと新しい名前のタグ。
// 前の名前のタグは読む前に分からないが、持ち主のタグで読んだイベントに付いた版から書く。
// 画面の revision と比べるのは、このボードの名前のイベントだけ（新しい名前のタグには、ほかのボードのイベントも並ぶため）
func BoardRenameBoundary(boardID ID, name Name) domain.Boundary[BoardRenameState] {
	owner := []domain.Tag{BoardNameOwnerTag(boardID)}
	return domain.NewBoundary(
		[]domain.Tag{owner[0], BoardNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (BoardRenameState, error) {
			return EvolveBoardRename(boardID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(owner, events)
	})
}
