package card

import "errors"

var (
	ErrQuantityNotPositive       = errors.New("card: quantity must be positive")
	ErrDeckTotalCountNotPositive = errors.New("card: deck total count must be positive")
)
