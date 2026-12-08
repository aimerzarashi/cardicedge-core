package studiorules

import (
	"errors"
	"strings"
	"unicode/utf8"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
)

type ID int64

var entityType = domain.NewEntityType("StudioRules")

func (ID) EntityType() domain.EntityType {
	return entityType
}

func (id ID) Int64() int64 {
	return int64(id)
}

func NewID(value int64) (ID, error) {
	if value <= 0 {
		return 0, errors.New("studio rules id must be positive")
	}
	return ID(value), nil
}

const MaxNameLength = 20

// 起動時に登録するルールの名前
const DefaultName = "デフォルト"

type Name string

// 長さは正規化する前の値で数える（画面で見える文字数で決まりを伝えるため）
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

// studio でマスタを作るときの決まり。何の決まりかで項目を分ける（game_rules と同じ形）。
// game でも表示する値（カード名・デッキ名の長さ）は入れない（変えると game の画面に響くため）。
// 項目をまたぐ決まりが無く、部品の決まりは board.NewSizeRange が確かめるので、生成関数は持たない
type Rules struct {
	// ボードの幅・高さの範囲
	Board board.SizeRange
}

// 起動時に登録するときの値。作るとき（とテストの用意）のほかは、この値を直接読まず登録したルールから読む
func Defaults() Rules {
	// 定数で失敗しないため、呼ぶ側に error を返さず panic にする
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	minSize, err := board.NewMinSize(1)
	must(err)
	maxSize, err := board.NewMaxSize(32)
	must(err)
	sizeRange, err := board.NewSizeRange(minSize, maxSize)
	must(err)
	return Rules{Board: sizeRange}
}
