package operator

import "errors"

var (
	ErrInvalidOperatorState        = errors.New("operator: invalid state")
	ErrInvalidOperatorEmailState   = errors.New("operator: invalid email state")
	ErrInvalidOperatorAccountState = errors.New("operator: invalid account state")
	ErrEmailAlreadyRegistered      = errors.New("operator: email already registered")
	ErrEmailNotRegistered          = errors.New("operator: email not registered")
	ErrEmailAlreadyLinked          = errors.New("operator: email already linked")
	ErrAccountAlreadyLinked        = errors.New("operator: account already linked")
)

// アカウントがもう紐づいている。紐づいた相手を持つ（ログインはその相手で続ける）
type AccountAlreadyLinkedError struct {
	OperatorID ID
}

func (e *AccountAlreadyLinkedError) Error() string {
	return ErrAccountAlreadyLinked.Error()
}

func (e *AccountAlreadyLinkedError) Unwrap() error {
	return ErrAccountAlreadyLinked
}
