package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// コマンドごとに、判断に要る値だけを持つ State を 1 つ置く（card と同じ。core#228）。
// 版・位置は持たない。対象が無い（登録していない・削除した）ことは State で表さず、Evolve が ErrGrantDeckNotFound を返す

type GrantDeckRegisterState struct {
	// 発行した ID の配布デッキがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかの配布デッキが使っている
	NameUsed bool
}

type GrantDeckSetCardCountsState struct {
	// 枚数が 0 のカードは持たない（DeckQuantity は 1 以上）
	Cards map[card.ID]card.DeckQuantity
	// 枚数を決めるカードのライフサイクルの状態（読むタグで読む）。登録されていないカードは入らない
	CardStatuses map[card.ID]card.Status
}

func (s GrantDeckSetCardCountsState) TotalCount() int {
	total := 0
	for _, quantity := range s.Cards {
		total += quantity.Int()
	}
	return total
}

type GrantDeckPublishState struct {
	Status Status
}

type GrantDeckRetireState struct {
	Status Status
}

// 削除は準備中かを見て、今の名前を手放す
type GrantDeckDeleteState struct {
	Status Status
	Name   Name
}
