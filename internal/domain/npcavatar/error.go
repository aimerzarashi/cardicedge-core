package npcavatar

import "errors"

var (
	ErrInvalidNPCAvatarState     = errors.New("npc avatar: invalid state")
	ErrInvalidNPCAvatarNameState = errors.New("npc avatar: invalid name state")
	ErrNameAlreadyRegistered     = errors.New("npc avatar: name already registered")
	// 登録していない・削除した NPC のアバターを操作しようとした
	ErrNPCAvatarNotFound = errors.New("npc avatar: not found")
	// 削除した NPC のアバターを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrNPCAvatarDeleted = errors.New("npc avatar: deleted")
	ErrNameEmpty        = errors.New("npc avatar: name is empty")
	ErrNameTooLong      = errors.New("npc avatar: name is too long")
	ErrStatusUnknown    = errors.New("npc avatar: unknown status")
	// 準備中の NPC のアバターを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("npc avatar: invalid status transition")
	// 準備中でない NPC のアバターを削除しようとした
	ErrNotDraft = errors.New("npc avatar: not draft")
	// 割り当ての一覧に、同じデッキ・思考パターンが 2 つ以上ある
	ErrAssignmentDuplicated = errors.New("npc avatar: assignment duplicated")
	// 新しく割り当てるデッキ・思考パターンが、無い（登録していない・削除した）か公開中でない
	ErrAssignmentUnavailable = errors.New("npc avatar: assignment unavailable")
)

// 新しく割り当てるもの（今の一覧に無いもの）のうち、使えないものの ID（割り当てる一覧の順）。
// 無いものと公開中でないものを分けるのは、画面の項目の誤りの型が違うため（NotFound と Unavailable）。
// 一覧の番号への写しは application 層の役目（ドメインは入力の項目名を知らない）
type AssignmentUnavailableError[I comparable] struct {
	NotFoundIDs    []I
	UnavailableIDs []I
}

func (e *AssignmentUnavailableError[I]) Error() string {
	return ErrAssignmentUnavailable.Error()
}

func (e *AssignmentUnavailableError[I]) Unwrap() error {
	return ErrAssignmentUnavailable
}
