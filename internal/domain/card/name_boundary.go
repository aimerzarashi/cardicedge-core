package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前の変更の境界。書くタグは、カードの名前の持ち主のタグと新しい名前のタグ。変える前の名前のタグも書くが、読む前には値が分からない。
// その版は、カードがその名前を得たイベントのタグに付いているので、境界が読んだイベントから集める（domain.WriteVersions）。
// 比べる位置は、このカードの名前のイベントだけ（新しい名前のタグには、ほかのカードのイベントも載るため）
func CardRenameBoundary(cardID ID, name Name) domain.Boundary[CardRenameState] {
	owner := CardNameOwnerTag(cardID)
	return domain.NewBoundary(
		[]domain.Tag{owner, CardNameTag(name)}, nil,
		func(events []domain.RecordedEvent) (CardRenameState, error) {
			return EvolveCardRename(cardID, name, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf([]domain.Tag{owner}, events)
	})
}
