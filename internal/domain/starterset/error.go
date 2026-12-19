package starterset

import "errors"

var (
	ErrInvalidStarterSetState     = errors.New("starter set: invalid state")
	ErrInvalidStarterSetNameState = errors.New("starter set: invalid name state")
	ErrNameAlreadyRegistered      = errors.New("starter set: name already registered")
	// 登録していないスターターセットを操作しようとした
	ErrStarterSetNotFound = errors.New("starter set: not found")
	// 削除したスターターセットを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrStarterSetDeleted = errors.New("starter set: deleted")
	ErrNameEmpty         = errors.New("starter set: name is empty")
	ErrNameTooLong       = errors.New("starter set: name is too long")
	// 公開したことがあるスターターセットを削除しようとした
	ErrAlreadyPublished = errors.New("starter set: already published")
	// 割り当ての一覧に、同じプリセットデッキ・ボード・NPC のアバターが 2 つ以上ある
	ErrAssignmentDuplicated = errors.New("starter set: assignment duplicated")
	// 新しく割り当てるプリセットデッキ・ボード・NPC のアバターが、無い（登録していない・削除した）か使用不可
	ErrAssignmentUnavailable = errors.New("starter set: assignment unavailable")
	// 使用可で公開するときの確かめを満たしていない。理由の一覧は *NotPublishableError
	ErrNotPublishable = errors.New("starter set: not publishable")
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
