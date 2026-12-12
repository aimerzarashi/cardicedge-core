package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// カード 1 枚の性能の境界。性能を変える操作が使う。登録されていなければ card.ErrCardNotFound
func CardSpec(cardID card.ID) Boundary[card.Card] {
	return Boundary[card.Card]{
		tags: []domain.Tag{card.CardSpecTag(cardID)},
		evolve: func(events []domain.RecordedEvent) (card.Card, error) {
			state, err := card.EvolveCard(card.CardSpecInitialState(cardID), events)
			if err != nil {
				return card.Card{}, err
			}
			current, ok := state.(card.Card)
			if !ok {
				return card.Card{}, card.ErrCardNotFound
			}
			return current, nil
		},
		position: func(state card.Card) int64 { return state.Position },
	}
}

// カード 1 枚のライフサイクルの状態の境界。公開・使用不可が使う。登録されていなければ card.ErrCardNotFound
func CardLifecycle(cardID card.ID) Boundary[card.CardLifecycle] {
	return Boundary[card.CardLifecycle]{
		tags: []domain.Tag{card.CardLifecycleTag(cardID)},
		evolve: func(events []domain.RecordedEvent) (card.CardLifecycle, error) {
			state, err := card.EvolveCardLifecycle(card.CardLifecycleInitialState(cardID), events)
			if err != nil {
				return card.CardLifecycle{}, err
			}
			current, ok := state.(card.CardLifecycle)
			if !ok {
				return card.CardLifecycle{}, card.ErrCardNotFound
			}
			return current, nil
		},
		position: func(state card.CardLifecycle) int64 { return state.Position },
	}
}

// 名前の名簿の境界。名前を変える操作が使う。カードの名前のタグで今の名前を、新しい名前のタグでその名前を使っているカードを読む。
// 前の名前のタグは読まない（その版は、カードがその名前を得たイベントに付いている。card.EvolveCardName）。
// 比べるのはこのカードの名前のイベントの位置だけ（新しい名前のタグには、ほかのカードのイベントも載るため）
func CardName(cardID card.ID, name card.Name) Boundary[card.CardNameState] {
	return Boundary[card.CardNameState]{
		tags: []domain.Tag{card.CardNameOwnerTag(cardID), card.CardNameTag(name)},
		evolve: func(events []domain.RecordedEvent) (card.CardNameState, error) {
			return card.EvolveCardName(cardID, name, events)
		},
		position: func(state card.CardNameState) int64 { return state.Position },
	}
}
