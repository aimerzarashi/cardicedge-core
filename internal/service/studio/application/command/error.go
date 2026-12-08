package command

import "errors"

var (
	ErrOperatorEmailAlreadyRegistered = errors.New("command: operator email already registered")
	ErrGameRulesNameAlreadyInUse      = errors.New("command: game rules name already in use")
	ErrStudioRulesNameAlreadyInUse    = errors.New("command: studio rules name already in use")
	// JWT の iss・sub の形が正しくない。presentation 層が 401 にする
	ErrInvalidCredentials = errors.New("command: invalid credentials")
)
