package player

import "errors"

var (
	ErrMaxDecksNotPositive   = errors.New("player: max decks must be positive")
	ErrMaxAvatarsNotPositive = errors.New("player: max avatars must be positive")
)
