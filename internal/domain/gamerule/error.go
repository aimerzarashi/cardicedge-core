package gamerule

import "errors"

var (
	ErrInvalidGameRuleState          = errors.New("game rule: invalid state")
	ErrGameRuleNotFound              = errors.New("game rule: not found")
	ErrInvalidGameRuleNameState      = errors.New("game rule: invalid name state")
	ErrGameRuleNameAlreadyRegistered = errors.New("game rule: name already registered")
	ErrNameEmpty                     = errors.New("game rule: name must not be empty")
	ErrNameTooLong                   = errors.New("game rule: name is too long")
)
