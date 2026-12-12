package studiorule

import "errors"

var (
	ErrInvalidStudioRuleState          = errors.New("studio rule: invalid state")
	ErrStudioRuleNotFound              = errors.New("studio rule: not found")
	ErrInvalidStudioRuleNameState      = errors.New("studio rule: invalid name state")
	ErrStudioRuleNameAlreadyRegistered = errors.New("studio rule: name already registered")
	ErrNameEmpty                       = errors.New("studio rule: name must not be empty")
	ErrNameTooLong                     = errors.New("studio rule: name is too long")
)
