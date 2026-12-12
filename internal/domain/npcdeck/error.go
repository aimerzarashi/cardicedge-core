package npcdeck

import "errors"

var (
	ErrInvalidNPCDeckState     = errors.New("npc deck: invalid state")
	ErrInvalidNPCDeckNameState = errors.New("npc deck: invalid name state")
	ErrNameAlreadyRegistered   = errors.New("npc deck: name already registered")
	// 登録していない・削除したNPC のデッキを操作しようとした
	ErrNPCDeckNotFound = errors.New("npc deck: not found")
	ErrNameEmpty       = errors.New("npc deck: name is empty")
	ErrNameTooLong     = errors.New("npc deck: name is too long")
	ErrStatusUnknown   = errors.New("npc deck: unknown status")
	// 準備中のNPC のデッキを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("npc deck: invalid status transition")
	// 準備中でないNPC のデッキを削除しようとした
	ErrNotDraft           = errors.New("npc deck: not draft")
	ErrTotalCountTooLarge = errors.New("npc deck: total card count is too large")
	// 同じカードを、枚数を決めるカードと外すカードの両方に入れた
	ErrCardConflict = errors.New("npc deck: card is both set and removed")
)
