package gamerules

import "errors"

var (
	ErrInvalidGameRulesState          = errors.New("game rules: invalid state")
	ErrInvalidGameRulesNameState      = errors.New("game rules: invalid name state")
	ErrGameRulesNameAlreadyRegistered = errors.New("game rules: name already registered")
	ErrNameEmpty                      = errors.New("game rules: name must not be empty")
	ErrNameTooLong                    = errors.New("game rules: name is too long")
)
