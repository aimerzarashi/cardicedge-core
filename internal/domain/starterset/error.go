package starterset

import "errors"

var (
	ErrInvalidStarterSetState            = errors.New("starter set: invalid state")
	ErrInvalidStarterSetNameState        = errors.New("starter set: invalid name state")
	ErrInvalidStarterSetPublicationState = errors.New("starter set: invalid publication state")
	ErrNameAlreadyRegistered             = errors.New("starter set: name already registered")
	// 登録していない・削除したスターターセットを操作しようとした
	ErrStarterSetNotFound = errors.New("starter set: not found")
	ErrNameEmpty          = errors.New("starter set: name is empty")
	ErrNameTooLong        = errors.New("starter set: name is too long")
	ErrStatusUnknown      = errors.New("starter set: unknown status")
	// 準備中のスターターセットを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("starter set: invalid status transition")
	// 準備中でないスターターセットを削除しようとした
	ErrNotDraft = errors.New("starter set: not draft")
	// 割り当ての一覧に、同じ配布デッキ・ボード・NPC のアバターが 2 つ以上ある
	ErrAssignmentDuplicated = errors.New("starter set: assignment duplicated")
	// 公開中の数の上限（MaxPublished）に達している
	ErrLimitReached = errors.New("starter set: limit reached")
)
