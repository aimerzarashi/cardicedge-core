package board

import "fmt"

// ボードの幅・高さの下限（studio_rules の Board.MinSize）。1 以上（0 以下の大きさの格子は作れない）
type MinSize int

func NewMinSize(value int) (MinSize, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: min size %d", ErrSizeRangeInvalid, value)
	}
	return MinSize(value), nil
}

func (m MinSize) Int() int {
	return int(m)
}

// ボードの幅・高さの上限（studio_rules の Board.MaxSize）。1 以上。下限以上かは SizeRange が確かめる
type MaxSize int

func NewMaxSize(value int) (MaxSize, error) {
	if value < 1 {
		return 0, fmt.Errorf("%w: max size %d", ErrSizeRangeInvalid, value)
	}
	return MaxSize(value), nil
}

func (m MaxSize) Int() int {
	return int(m)
}

// 幅・高さの範囲（両端を含む）。幅と高さで範囲を分けないのは、縦長・横長のボードを同じ決まりで作れるようにするため。
// 範囲の意味の持ち主は board のため型をここに置く（studiorules が持つ値の型。studiorules から board へ向く向きにして、循環を避ける）。
// 上限が下限以上という項目をまたぐ決まりがあるので、生成関数を持つ
type SizeRange struct {
	MinSize MinSize
	MaxSize MaxSize
}

func NewSizeRange(minSize MinSize, maxSize MaxSize) (SizeRange, error) {
	if maxSize.Int() < minSize.Int() {
		return SizeRange{}, fmt.Errorf("%w: max size %d is below min size %d", ErrSizeRangeInvalid, maxSize, minSize)
	}
	return SizeRange{MinSize: minSize, MaxSize: maxSize}, nil
}
