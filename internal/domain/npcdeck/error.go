package npcdeck

import (
	"errors"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

var (
	ErrInvalidNPCDeckState     = errors.New("npc deck: invalid state")
	ErrInvalidNPCDeckNameState = errors.New("npc deck: invalid name state")
	ErrNameAlreadyRegistered   = errors.New("npc deck: name already registered")
	// 登録していない NPC のデッキを操作しようとした
	ErrNPCDeckNotFound = errors.New("npc deck: not found")
	// 削除した NPC のデッキを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrNPCDeckDeleted = errors.New("npc deck: deleted")
	ErrNameEmpty      = errors.New("npc deck: name is empty")
	ErrNameTooLong    = errors.New("npc deck: name is too long")
	ErrStatusUnknown  = errors.New("npc deck: unknown status")
	// 準備中の NPC のデッキを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("npc deck: invalid status transition")
	// 準備中でない NPC のデッキを削除しようとした
	ErrNotDraft           = errors.New("npc deck: not draft")
	ErrTotalCountTooLarge = errors.New("npc deck: total card count is too large")
	// 同じカードを、枚数を決めるカードと外すカードの両方に入れた
	ErrCardConflict = errors.New("npc deck: card is both set and removed")
	// 新しく入れるカードが公開中でない
	ErrCardUnavailable = errors.New("npc deck: card is not published")
)

// 新しく入れるカードのうち、公開中でないもの。application 層がカードごとの入力の誤りに写すため、カードを持つ
type CardsUnavailableError struct {
	CardIDs []card.ID
}

func (e *CardsUnavailableError) Error() string {
	return ErrCardUnavailable.Error()
}

func (e *CardsUnavailableError) Unwrap() error {
	return ErrCardUnavailable
}
