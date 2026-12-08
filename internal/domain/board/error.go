package board

import "errors"

var (
	// 範囲の下限・上限が 1 未満、または上限が下限未満
	ErrSizeRangeInvalid = errors.New("board: size range is invalid")
)
