package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの境界

// 登録の境界。書くタグは、発行した ID のレイアウト・既定のルール・ライフサイクルの状態・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func BoardRegisterBoundary(boardID ID, name Name) domain.Boundary[BoardRegisterState] {
	writeTags := []domain.Tag{
		BoardLayoutSpecTag(boardID),
		BoardDefaultRulesSpecTag(boardID),
		BoardLifecycleTag(boardID),
		BoardNameTag(name),
		BoardNameOwnerTag(boardID),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (BoardRegisterState, error) {
			return EvolveBoardRegister(boardID, name, events)
		},
	)
}

// レイアウト・既定のルール・公開・使用不可はそれぞれのタグだけに書く（互いに衝突させず、互いの revision も古くしない）

func BoardChangeLayoutBoundary(boardID ID) domain.Boundary[BoardChangeLayoutState] {
	return domain.NewBoundary(
		[]domain.Tag{BoardLayoutSpecTag(boardID)}, nil,
		func(events []domain.RecordedEvent) (BoardChangeLayoutState, error) {
			return EvolveBoardChangeLayout(boardID, events)
		},
	)
}

func BoardChangeDefaultRulesBoundary(boardID ID) domain.Boundary[BoardChangeDefaultRulesState] {
	return domain.NewBoundary(
		[]domain.Tag{BoardDefaultRulesSpecTag(boardID)}, nil,
		func(events []domain.RecordedEvent) (BoardChangeDefaultRulesState, error) {
			return EvolveBoardChangeDefaultRules(boardID, events)
		},
	)
}

func BoardPublishBoundary(boardID ID) domain.Boundary[BoardPublishState] {
	return domain.NewBoundary(
		[]domain.Tag{BoardLifecycleTag(boardID)}, nil,
		func(events []domain.RecordedEvent) (BoardPublishState, error) {
			return EvolveBoardPublish(boardID, events)
		},
	)
}

func BoardRetireBoundary(boardID ID) domain.Boundary[BoardRetireState] {
	return domain.NewBoundary(
		[]domain.Tag{BoardLifecycleTag(boardID)}, nil,
		func(events []domain.RecordedEvent) (BoardRetireState, error) {
			return EvolveBoardRetire(boardID, events)
		},
	)
}

// 削除はすべての面を終えるので、レイアウト・既定のルール・ライフサイクルの状態・名前の持ち主のタグに書き、どれかが画面の見た時点より後に
// 変わっていれば断る。今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.WriteVersions）
func BoardDeleteBoundary(boardID ID) domain.Boundary[BoardDeleteState] {
	writeTags := []domain.Tag{
		BoardLayoutSpecTag(boardID),
		BoardDefaultRulesSpecTag(boardID),
		BoardLifecycleTag(boardID),
		BoardNameOwnerTag(boardID),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (BoardDeleteState, error) {
			return EvolveBoardDelete(boardID, events)
		},
	)
}
