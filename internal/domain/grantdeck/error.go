package grantdeck

import (
	"errors"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

var (
	ErrInvalidGrantDeckState     = errors.New("grant deck: invalid state")
	ErrInvalidGrantDeckNameState = errors.New("grant deck: invalid name state")
	ErrNameAlreadyRegistered     = errors.New("grant deck: name already registered")
	// 登録していない配布デッキを操作しようとした
	ErrGrantDeckNotFound = errors.New("grant deck: not found")
	// 削除した配布デッキを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrGrantDeckDeleted = errors.New("grant deck: deleted")
	ErrNameEmpty        = errors.New("grant deck: name is empty")
	ErrNameTooLong      = errors.New("grant deck: name is too long")
	ErrStatusUnknown    = errors.New("grant deck: unknown status")
	// 準備中の配布デッキを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("grant deck: invalid status transition")
	// 準備中でない配布デッキを削除しようとした
	ErrNotDraft           = errors.New("grant deck: not draft")
	ErrTotalCountTooLarge = errors.New("grant deck: total card count is too large")
	// 同じカードを、枚数を決めるカードと外すカードの両方に入れた
	ErrCardConflict = errors.New("grant deck: card is both set and removed")
	// 新しく入れるカードが公開中でない
	ErrCardUnavailable = errors.New("grant deck: card is not published")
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
