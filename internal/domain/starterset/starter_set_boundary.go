package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// コマンドごとの境界

// 登録の境界。書くタグは、発行した ID の 3 つの割り当て・ライフサイクルの状態・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func StarterSetRegisterBoundary(starterSetID ID, name Name) domain.Boundary[StarterSetRegisterState] {
	writeTags := []domain.Tag{
		StarterSetGrantDecksSpecTag(starterSetID),
		StarterSetUnlockBoardsSpecTag(starterSetID),
		StarterSetUnlockNPCAvatarsSpecTag(starterSetID),
		StarterSetLifecycleTag(starterSetID),
		StarterSetNameTag(name),
		StarterSetNameOwnerTag(starterSetID),
	}
	return domain.NewBoundary(writeTags, nil, func(events []domain.RecordedEvent) (StarterSetRegisterState, error) {
		return EvolveStarterSetRegister(starterSetID, name, events)
	})
}

// 配るデッキの割り当ての境界。書くのは配るデッキのタグ、読むのは割り当てる配布デッキのライフサイクルのタグ
// （新しく割り当てるものが公開中かを見るため）。読むタグは画面の revision と比べず、保存のときに進んでいないことだけを確かめる
// （読んでから保存するまでの間に使用不可にされたら、読み直して判断し直す）。相手の側はスターターセットのタグを読まないので、
// 相手の公開・使用不可はこの操作を待たない。どれが新しいかは読むまで分からないので、割り当てるものをすべて読む。
// core#227 の決定 G（読むが衝突の条件に入れない）を、2026-12-14 に読むタグで保存の衝突に入れる形へ変えた
func StarterSetSetGrantDecksBoundary(
	starterSetID ID, grantDeckIDs []grantdeck.ID,
) domain.Boundary[StarterSetSetGrantDecksState] {
	readTags := make([]domain.Tag, 0, len(grantDeckIDs))
	for _, grantDeckID := range grantDeckIDs {
		readTags = append(readTags, grantdeck.GrantDeckLifecycleTag(grantDeckID))
	}
	return domain.NewBoundary(
		[]domain.Tag{StarterSetGrantDecksSpecTag(starterSetID)}, readTags,
		func(events []domain.RecordedEvent) (StarterSetSetGrantDecksState, error) {
			return EvolveStarterSetSetGrantDecks(starterSetID, grantDeckIDs, events)
		},
	)
}

// 解放するボードの割り当ての境界。StarterSetSetGrantDecksBoundary と同じ形
func StarterSetSetUnlockBoardsBoundary(
	starterSetID ID, boardIDs []board.ID,
) domain.Boundary[StarterSetSetUnlockBoardsState] {
	readTags := make([]domain.Tag, 0, len(boardIDs))
	for _, boardID := range boardIDs {
		readTags = append(readTags, board.BoardLifecycleTag(boardID))
	}
	return domain.NewBoundary(
		[]domain.Tag{StarterSetUnlockBoardsSpecTag(starterSetID)}, readTags,
		func(events []domain.RecordedEvent) (StarterSetSetUnlockBoardsState, error) {
			return EvolveStarterSetSetUnlockBoards(starterSetID, boardIDs, events)
		},
	)
}

// 解放する NPC のアバターの割り当ての境界。StarterSetSetGrantDecksBoundary と同じ形
func StarterSetSetUnlockNPCAvatarsBoundary(
	starterSetID ID, npcAvatarIDs []npcavatar.ID,
) domain.Boundary[StarterSetSetUnlockNPCAvatarsState] {
	readTags := make([]domain.Tag, 0, len(npcAvatarIDs))
	for _, npcAvatarID := range npcAvatarIDs {
		readTags = append(readTags, npcavatar.NPCAvatarLifecycleTag(npcAvatarID))
	}
	return domain.NewBoundary(
		[]domain.Tag{StarterSetUnlockNPCAvatarsSpecTag(starterSetID)}, readTags,
		func(events []domain.RecordedEvent) (StarterSetSetUnlockNPCAvatarsState, error) {
			return EvolveStarterSetSetUnlockNPCAvatars(starterSetID, npcAvatarIDs, events)
		},
	)
}

// 公開・使用不可の境界。書くのはこのスターターセットのライフサイクルのタグと公開の枠のタグ（公開・使用不可のイベントが両方を持つため、
// 公開の枠は読むタグにできない）。公開の枠はすべてのスターターセットの公開・使用不可が並ぶので、同時の公開・使用不可と衝突し、
// 読み直して判断し直す。画面の revision と比べる位置は、このスターターセットのライフサイクルのイベントだけ
// （ほかのスターターセットの公開・使用不可で、画面が見たこのスターターセットを古くしない）

func StarterSetPublishBoundary(starterSetID ID) domain.Boundary[StarterSetPublishState] {
	lifecycle := []domain.Tag{StarterSetLifecycleTag(starterSetID)}
	return domain.NewBoundary(
		[]domain.Tag{lifecycle[0], StarterSetPublicationTag()}, nil,
		func(events []domain.RecordedEvent) (StarterSetPublishState, error) {
			return EvolveStarterSetPublish(starterSetID, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(lifecycle, events)
	})
}

func StarterSetRetireBoundary(starterSetID ID) domain.Boundary[StarterSetRetireState] {
	lifecycle := []domain.Tag{StarterSetLifecycleTag(starterSetID)}
	return domain.NewBoundary(
		[]domain.Tag{lifecycle[0], StarterSetPublicationTag()}, nil,
		func(events []domain.RecordedEvent) (StarterSetRetireState, error) {
			return EvolveStarterSetRetire(starterSetID, events)
		},
	).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf(lifecycle, events)
	})
}

// 削除はすべての面を終えるので、3 つの割り当て・ライフサイクルの状態・名前の持ち主のタグに書き、
// どれかが画面の見た時点より後に変わっていれば断る。今の名前のタグは読む前に分からないが、
// 持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.WriteVersions）
func StarterSetDeleteBoundary(starterSetID ID) domain.Boundary[StarterSetDeleteState] {
	writeTags := []domain.Tag{
		StarterSetGrantDecksSpecTag(starterSetID),
		StarterSetUnlockBoardsSpecTag(starterSetID),
		StarterSetUnlockNPCAvatarsSpecTag(starterSetID),
		StarterSetLifecycleTag(starterSetID),
		StarterSetNameOwnerTag(starterSetID),
	}
	return domain.NewBoundary(writeTags, nil, func(events []domain.RecordedEvent) (StarterSetDeleteState, error) {
		return EvolveStarterSetDelete(starterSetID, events)
	})
}
