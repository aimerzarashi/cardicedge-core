package operator

import "errors"

var (
	ErrInvalidOperatorState           = errors.New("operator: invalid state")
	ErrInvalidOperatorEmailState      = errors.New("operator: invalid email state")
	ErrInvalidOperatorAccountState    = errors.New("operator: invalid account state")
	ErrOperatorEmailAlreadyRegistered = errors.New("operator: email already registered")
	ErrOperatorEmailNotRegistered     = errors.New("operator: email not registered")
	ErrOperatorEmailAlreadyLinked     = errors.New("operator: email already linked")
	ErrOperatorAccountAlreadyLinked   = errors.New("operator: account already linked")
)
