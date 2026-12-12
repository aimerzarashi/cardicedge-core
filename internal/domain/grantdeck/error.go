package grantdeck

import "errors"

var (
	ErrInvalidGrantDeckState     = errors.New("grant deck: invalid state")
	ErrInvalidGrantDeckNameState = errors.New("grant deck: invalid name state")
	ErrNameAlreadyRegistered     = errors.New("grant deck: name already registered")
	// 登録していない・削除した配布デッキを操作しようとした
	ErrGrantDeckNotFound = errors.New("grant deck: not found")
	ErrNameEmpty         = errors.New("grant deck: name is empty")
	ErrNameTooLong       = errors.New("grant deck: name is too long")
	ErrStatusUnknown     = errors.New("grant deck: unknown status")
	// 準備中の配布デッキを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("grant deck: invalid status transition")
	// 準備中でない配布デッキを削除しようとした
	ErrNotDraft           = errors.New("grant deck: not draft")
	ErrTotalCountTooLarge = errors.New("grant deck: total card count is too large")
	// 同じカードを、枚数を決めるカードと外すカードの両方に入れた
	ErrCardConflict = errors.New("grant deck: card is both set and removed")
)
