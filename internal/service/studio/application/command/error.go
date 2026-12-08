package command

import "errors"

var (
	ErrOperatorEmailAlreadyRegistered = errors.New("command: operator email already registered")
	// JWT の iss・sub の形が正しくない。presentation 層が 401 にする
	ErrInvalidCredentials = errors.New("command: invalid credentials")
)
