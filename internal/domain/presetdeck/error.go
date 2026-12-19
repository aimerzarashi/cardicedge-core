package presetdeck

import (
	"errors"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

var (
	ErrInvalidPresetDeckState     = errors.New("grant deck: invalid state")
	ErrInvalidPresetDeckNameState = errors.New("grant deck: invalid name state")
	ErrNameAlreadyRegistered      = errors.New("grant deck: name already registered")
	// 登録していないプリセットデッキを操作しようとした
	ErrPresetDeckNotFound = errors.New("grant deck: not found")
	// 削除したプリセットデッキを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrPresetDeckDeleted = errors.New("grant deck: deleted")
	ErrNameEmpty         = errors.New("grant deck: name is empty")
	ErrNameTooLong       = errors.New("grant deck: name is too long")
	ErrStatusUnknown     = errors.New("grant deck: unknown status")
	// 準備中のプリセットデッキを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("grant deck: invalid status transition")
	// 準備中でないプリセットデッキを削除しようとした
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
