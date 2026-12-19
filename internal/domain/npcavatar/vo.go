package npcavatar

import (
	"errors"
	"strings"
	"unicode/utf8"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

type ID int64

var entityType = domain.NewEntityType("NPCAvatar")

func (ID) EntityType() domain.EntityType {
	return entityType
}

func (id ID) Int64() int64 {
	return int64(id)
}

func NewID(value int64) (ID, error) {
	if value <= 0 {
		return 0, errors.New("npc avatar id must be positive")
	}
	return ID(value), nil
}

// プレイヤーのアバター（avatar.MaxNameLength）と今は同じ長さだが、参照せずに値を持つ。
// どちらかだけ変えたくなったときに分けられなくなるため
const MaxNameLength = 20

type Name string

// 長さは正規化する前の値（表示する値）で数える（card.NewName と同じ理由）
func NewName(value string) (Name, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", ErrNameEmpty
	}
	if utf8.RuneCountInString(trimmed) > MaxNameLength {
		return "", ErrNameTooLong
	}
	return Name(trimmed), nil
}

func (n Name) String() string {
	return string(n)
}
