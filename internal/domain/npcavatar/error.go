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
	// 公開したことがある NPC のアバターを削除しようとした
	ErrAlreadyPublished = errors.New("npc avatar: already published")
	// 割り当ての一覧に、同じデッキ・思考パターンが 2 つ以上ある
	ErrAssignmentDuplicated = errors.New("npc avatar: assignment duplicated")
	// 新しく割り当てるデッキ・思考パターンが、無い（登録していない・削除した）か使用不可
	ErrAssignmentUnavailable = errors.New("npc avatar: assignment unavailable")
	// 使用可で公開するときの確かめを満たしていない。理由の一覧は *NotPublishableError
	ErrNotPublishable = errors.New("npc avatar: not publishable")
)

// 新しく割り当てるもの（今の一覧に無いもの）のうち、使えないものの ID（割り当てる一覧の順）。
// 無いものと使用不可のものを分けるのは、画面の項目の誤りの型が違うため（NotFound と Unavailable）。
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
