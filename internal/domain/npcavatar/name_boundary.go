package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前を変える境界（npcdeck.NPCDeckRenameBoundary と同じ形）。書くタグは NPC のアバターの持ち主のタグと新しい名前のタグ。
// 前の名前のタグは読む前に分からないが、持ち主のタグで読んだイベントに付いた版から書く。
// 画面の revision と比べるのは、この NPC のアバターの名前のイベントだけ（新しい名前のタグには、ほかの NPC のアバターのイベントも並ぶため）
func NPCAvatarRenameBoundary(npcAvatarID ID, name Name) domain.Boundary[NPCAvatarRenameState] {
	owner := []domain.Tag{NPCAvatarNameOwnerTag(npcAvatarID)}
	return domain.NewBoundary(
		[]domain.Tag{owner[0], NPCAvatarNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (NPCAvatarRenameState, error) {
			return EvolveNPCAvatarRename(npcAvatarID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(owner, events)
	})
}
