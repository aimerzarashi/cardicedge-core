package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// コマンドごとの境界

// 登録の境界。書くタグは、発行した ID の使うデッキ・使う思考パターン・ライフサイクルの状態・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func NPCAvatarRegisterBoundary(npcAvatarID ID, name Name) domain.Boundary[NPCAvatarRegisterState] {
	writeTags := []domain.Tag{
		NPCAvatarDecksSpecTag(npcAvatarID), NPCAvatarMindsetsSpecTag(npcAvatarID), NPCAvatarLifecycleTag(npcAvatarID),
		NPCAvatarNameTag(name), NPCAvatarNameOwnerTag(npcAvatarID),
	}
	return domain.NewBoundary(writeTags, nil, func(events []domain.RecordedEvent) (NPCAvatarRegisterState, error) {
		return EvolveNPCAvatarRegister(npcAvatarID, name, events)
	})
}

// デッキの割り当ての境界。書くのは使うデッキのタグ、読むのは割り当てるデッキのライフサイクルのタグ（新しく割り当てるデッキが公開中かを見るため）。
// 読むタグは画面の revision と比べず、保存のときに進んでいないことだけを確かめる（読んでから保存するまでの間に使用不可にされたら、
// 読み直して判断し直す）。デッキの側は NPC のアバターのタグを読まないので、デッキの公開・使用不可はこの操作を待たない。
// どのデッキが新しいかは読むまで分からないので、割り当てるデッキをすべて読む（今の一覧のデッキが使用不可になっても、
// 読み直して同じ判断になるだけ）。core#226 の決定 G（読むが衝突の条件に入れない）を、2026-12-14 に読むタグで保存の衝突に入れる形へ変えた
func NPCAvatarSetDecksBoundary(npcAvatarID ID, npcDeckIDs []npcdeck.ID) domain.Boundary[NPCAvatarSetDecksState] {
	readTags := make([]domain.Tag, 0, len(npcDeckIDs))
	for _, npcDeckID := range npcDeckIDs {
		readTags = append(readTags, npcdeck.NPCDeckLifecycleTag(npcDeckID))
	}
	return domain.NewBoundary(
		[]domain.Tag{NPCAvatarDecksSpecTag(npcAvatarID)}, readTags,
		func(events []domain.RecordedEvent) (NPCAvatarSetDecksState, error) {
			return EvolveNPCAvatarSetDecks(npcAvatarID, npcDeckIDs, events)
		},
	)
}

// 思考パターンの割り当ての境界。NPCAvatarSetDecksBoundary と同じ形
func NPCAvatarSetMindsetsBoundary(
	npcAvatarID ID, npcMindsetIDs []npcmindset.ID,
) domain.Boundary[NPCAvatarSetMindsetsState] {
	readTags := make([]domain.Tag, 0, len(npcMindsetIDs))
	for _, npcMindsetID := range npcMindsetIDs {
		readTags = append(readTags, npcmindset.NPCMindsetLifecycleTag(npcMindsetID))
	}
	return domain.NewBoundary(
		[]domain.Tag{NPCAvatarMindsetsSpecTag(npcAvatarID)}, readTags,
		func(events []domain.RecordedEvent) (NPCAvatarSetMindsetsState, error) {
			return EvolveNPCAvatarSetMindsets(npcAvatarID, npcMindsetIDs, events)
		},
	)
}

// 公開・使用不可はライフサイクルのタグだけに書く（割り当てと衝突させず、互いの revision も古くしない）

func NPCAvatarPublishBoundary(npcAvatarID ID) domain.Boundary[NPCAvatarPublishState] {
	return domain.NewBoundary(
		[]domain.Tag{NPCAvatarLifecycleTag(npcAvatarID)}, nil,
		func(events []domain.RecordedEvent) (NPCAvatarPublishState, error) {
			return EvolveNPCAvatarPublish(npcAvatarID, events)
		},
	)
}

func NPCAvatarRetireBoundary(npcAvatarID ID) domain.Boundary[NPCAvatarRetireState] {
	return domain.NewBoundary(
		[]domain.Tag{NPCAvatarLifecycleTag(npcAvatarID)}, nil,
		func(events []domain.RecordedEvent) (NPCAvatarRetireState, error) {
			return EvolveNPCAvatarRetire(npcAvatarID, events)
		},
	)
}

// 削除はすべての面を終えるので、使うデッキ・使う思考パターン・ライフサイクルの状態・名前の持ち主のタグに書き、
// どれかが画面の見た時点より後に変わっていれば断る。今の名前のタグは読む前に分からないが、
// 持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.WriteVersions）
func NPCAvatarDeleteBoundary(npcAvatarID ID) domain.Boundary[NPCAvatarDeleteState] {
	writeTags := []domain.Tag{
		NPCAvatarDecksSpecTag(npcAvatarID), NPCAvatarMindsetsSpecTag(npcAvatarID), NPCAvatarLifecycleTag(npcAvatarID),
		NPCAvatarNameOwnerTag(npcAvatarID),
	}
	return domain.NewBoundary(writeTags, nil, func(events []domain.RecordedEvent) (NPCAvatarDeleteState, error) {
		return EvolveNPCAvatarDelete(npcAvatarID, events)
	})
}
