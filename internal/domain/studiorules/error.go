package studiorules

import "errors"

var (
	ErrInvalidStudioRulesState          = errors.New("studio rules: invalid state")
	ErrInvalidStudioRulesNameState      = errors.New("studio rules: invalid name state")
	ErrStudioRulesNameAlreadyRegistered = errors.New("studio rules: name already registered")
	ErrNameEmpty                        = errors.New("studio rules: name must not be empty")
	ErrNameTooLong                      = errors.New("studio rules: name is too long")
)
