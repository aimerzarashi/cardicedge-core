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
	// 公開したことがある NPC のデッキを削除しようとした
	ErrAlreadyPublished   = errors.New("npc deck: already published")
	ErrTotalCountTooLarge = errors.New("npc deck: total card count is too large")
	// 同じカードを、枚数を決めるカードと外すカードの両方に入れた
	ErrCardConflict = errors.New("npc deck: card is both set and removed")
	// 新しく入れるカードが使用不可
	ErrCardUnavailable = errors.New("npc deck: card is unavailable")
	// 使用可で公開するときの確かめを満たしていない。理由の一覧は *NotPublishableError
	ErrNotPublishable = errors.New("npc deck: not publishable")
)

// 新しく入れるカードのうち、使用不可のもの。application 層がカードごとの入力の誤りに写すため、カードを持つ
type CardsUnavailableError struct {
	CardIDs []card.ID
}

func (e *CardsUnavailableError) Error() string {
	return ErrCardUnavailable.Error()
}

func (e *CardsUnavailableError) Unwrap() error {
	return ErrCardUnavailable
}

// 理由は 1 つ目で止めずにすべて持つ（画面で 1 つ直すたびに次の理由が出ないように）
type NotPublishableError struct {
	Problems []PublishProblem
}

func (e *NotPublishableError) Error() string {
	return ErrNotPublishable.Error()
}

func (e *NotPublishableError) Unwrap() error {
	return ErrNotPublishable
}
