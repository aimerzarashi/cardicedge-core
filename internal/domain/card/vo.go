package card

// 同じカードをデッキに入れられる上限の枚数（game_rules の Deck.MaxCardDuplicates）。1 以上
type MaxDeckQuantity int

func NewMaxDeckQuantity(value int) (MaxDeckQuantity, error) {
	if value <= 0 {
		return 0, ErrQuantityNotPositive
	}
	return MaxDeckQuantity(value), nil
}

func (m MaxDeckQuantity) Int() int {
	return int(m)
}

// デッキに入れるカードの合計の枚数（game_rules の Deck.TotalCardCount。デッキはちょうどこの枚数にする）。1 以上。
// カードをデッキに入れる枚数の決まりの持ち主は card のため、枚数の型（MaxDeckQuantity）と並べてここに置く
type DeckTotalCount int

func NewDeckTotalCount(value int) (DeckTotalCount, error) {
	if value <= 0 {
		return 0, ErrDeckTotalCountNotPositive
	}
	return DeckTotalCount(value), nil
}

func (c DeckTotalCount) Int() int {
	return int(c)
}
