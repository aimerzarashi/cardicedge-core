package npcmindset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前を変える境界（board.BoardRenameBoundary と同じ形）。書くタグは思考パターンの持ち主のタグと新しい名前のタグ。
// 前の名前のタグは読む前に分からないが、持ち主のタグで読んだイベントに付いた版から書く。
// 画面の revision と比べるのは、この思考パターンの名前のイベントだけ（新しい名前のタグには、ほかの思考パターンのイベントも並ぶため）
func NPCMindsetRenameBoundary(npcMindsetID ID, name Name) domain.Boundary[NPCMindsetRenameState] {
	owner := []domain.Tag{NPCMindsetNameOwnerTag(npcMindsetID)}
	return domain.NewBoundary(
		[]domain.Tag{owner[0], NPCMindsetNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (NPCMindsetRenameState, error) {
			return EvolveNPCMindsetRename(npcMindsetID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(owner, events)
	})
}
