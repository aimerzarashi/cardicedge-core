package npcdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前を変える境界（grantdeck.GrantDeckRenameBoundary と同じ形）。書くタグは NPC のデッキの持ち主のタグと新しい名前のタグ。
// 前の名前のタグは読む前に分からないが、持ち主のタグで読んだイベントに付いた版から書く。
// 画面の revision と比べるのは、この NPC のデッキの名前のイベントだけ（新しい名前のタグには、ほかの NPC のデッキのイベントも並ぶため）
func NPCDeckRenameBoundary(npcDeckID ID, name Name) domain.Boundary[NPCDeckRenameState] {
	owner := []domain.Tag{NPCDeckNameOwnerTag(npcDeckID)}
	return domain.NewBoundary(
		[]domain.Tag{owner[0], NPCDeckNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (NPCDeckRenameState, error) {
			return EvolveNPCDeckRename(npcDeckID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(owner, events)
	})
}
