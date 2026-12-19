package starterset

import "errors"

var (
	ErrInvalidStarterSetState            = errors.New("starter set: invalid state")
	ErrInvalidStarterSetNameState        = errors.New("starter set: invalid name state")
	ErrInvalidStarterSetPublicationState = errors.New("starter set: invalid publication state")
	ErrNameAlreadyRegistered             = errors.New("starter set: name already registered")
	// 登録していないスターターセットを操作しようとした
	ErrStarterSetNotFound = errors.New("starter set: not found")
	// 削除したスターターセットを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrStarterSetDeleted = errors.New("starter set: deleted")
	ErrNameEmpty         = errors.New("starter set: name is empty")
	ErrNameTooLong       = errors.New("starter set: name is too long")
	ErrStatusUnknown     = errors.New("starter set: unknown status")
	// 準備中のスターターセットを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("starter set: invalid status transition")
	// 準備中でないスターターセットを削除しようとした
	ErrNotDraft = errors.New("starter set: not draft")
	// 割り当ての一覧に、同じプリセットデッキ・ボード・NPC のアバターが 2 つ以上ある
	ErrAssignmentDuplicated = errors.New("starter set: assignment duplicated")
	// 公開中の数の上限（MaxPublished）に達している
	ErrLimitReached = errors.New("starter set: limit reached")
	// 新しく割り当てるプリセットデッキ・ボード・NPC のアバターが、無い（登録していない・削除した）か公開中でない
	ErrAssignmentUnavailable = errors.New("starter set: assignment unavailable")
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
