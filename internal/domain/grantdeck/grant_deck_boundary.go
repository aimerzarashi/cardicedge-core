package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// コマンドごとの境界

// 登録の境界。書くタグは、発行した ID の性能・ライフサイクル・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func GrantDeckRegisterBoundary(grantDeckID ID, name Name) domain.Boundary[GrantDeckRegisterState] {
	writeTags := []domain.Tag{
		GrantDeckSpecTag(grantDeckID),
		GrantDeckLifecycleTag(grantDeckID),
		GrantDeckNameTag(name),
		GrantDeckNameOwnerTag(grantDeckID),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (GrantDeckRegisterState, error) {
			return EvolveGrantDeckRegister(grantDeckID, name, events)
		},
	)
}

// 枚数を変える境界。書くのは性能のタグ、読むのは枚数を決めるカードのライフサイクルのタグ（新しく入れるカードが公開中かを見るため）。
// 読むタグは画面の revision と比べず、保存のときに進んでいないことだけを確かめる（読んでから保存するまでの間に使用不可にされたら、
// 読み直して判断し直す）。カードの側は配布デッキのタグを読まないので、カードの公開・使用不可はこの操作を待たない。
// どのカードが新しいかは読むまで分からないので、枚数を決めるカードをすべて読む（今入っているカードが使用不可になっても、
// 読み直して同じ判断になるだけ）
func GrantDeckSetCardCountsBoundary(
	grantDeckID ID, cardIDs []card.ID,
) domain.Boundary[GrantDeckSetCardCountsState] {
	readTags := make([]domain.Tag, 0, len(cardIDs))
	for _, cardID := range cardIDs {
		readTags = append(readTags, card.CardLifecycleTag(cardID))
	}
	return domain.NewBoundary(
		[]domain.Tag{GrantDeckSpecTag(grantDeckID)}, readTags,
		func(events []domain.RecordedEvent) (GrantDeckSetCardCountsState, error) {
			return EvolveGrantDeckSetCardCounts(grantDeckID, cardIDs, events)
		},
	)
}

// 公開・使用不可はライフサイクルのタグだけに書く（枚数の変更と衝突させず、互いの revision も古くしない）

func GrantDeckPublishBoundary(grantDeckID ID) domain.Boundary[GrantDeckPublishState] {
	return domain.NewBoundary(
		[]domain.Tag{GrantDeckLifecycleTag(grantDeckID)}, nil,
		func(events []domain.RecordedEvent) (GrantDeckPublishState, error) {
			return EvolveGrantDeckPublish(grantDeckID, events)
		},
	)
}

func GrantDeckRetireBoundary(grantDeckID ID) domain.Boundary[GrantDeckRetireState] {
	return domain.NewBoundary(
		[]domain.Tag{GrantDeckLifecycleTag(grantDeckID)}, nil,
		func(events []domain.RecordedEvent) (GrantDeckRetireState, error) {
			return EvolveGrantDeckRetire(grantDeckID, events)
		},
	)
}

// 削除はすべての面を終えるので、性能・ライフサイクル・名前の持ち主のタグに書き、どれかが画面の見た時点より後に変わっていれば断る。
// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.WriteVersions）
func GrantDeckDeleteBoundary(grantDeckID ID) domain.Boundary[GrantDeckDeleteState] {
	writeTags := []domain.Tag{
		GrantDeckSpecTag(grantDeckID),
		GrantDeckLifecycleTag(grantDeckID),
		GrantDeckNameOwnerTag(grantDeckID),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (GrantDeckDeleteState, error) {
			return EvolveGrantDeckDelete(grantDeckID, events)
		},
	)
}
