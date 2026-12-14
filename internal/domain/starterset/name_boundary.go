package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前を変える境界（npcavatar.NPCAvatarRenameBoundary と同じ形）。書くタグはスターターセットの持ち主のタグと新しい名前のタグ。
// 前の名前のタグは読む前に分からないが、持ち主のタグで読んだイベントに付いた版から書く。
// 画面の revision と比べるのは、このスターターセットの名前のイベントだけ（新しい名前のタグには、ほかのスターターセットのイベントも並ぶため）
func StarterSetRenameBoundary(starterSetID ID, name Name) domain.Boundary[StarterSetRenameState] {
	owner := []domain.Tag{StarterSetNameOwnerTag(starterSetID)}
	return domain.NewBoundary(
		[]domain.Tag{owner[0], StarterSetNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (StarterSetRenameState, error) {
			return EvolveStarterSetRename(starterSetID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(owner, events)
	})
}
