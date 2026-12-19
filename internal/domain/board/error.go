package board

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidBoardState     = errors.New("board: invalid state")
	ErrInvalidBoardNameState = errors.New("board: invalid name state")
	ErrNameAlreadyRegistered = errors.New("board: name already registered")
	// 登録していないボードを操作しようとした
	ErrBoardNotFound = errors.New("board: not found")
	// 削除したボードを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrBoardDeleted       = errors.New("board: deleted")
	ErrNameEmpty          = errors.New("board: name is empty")
	ErrNameTooLong        = errors.New("board: name is too long")
	ErrTileKindUnknown    = errors.New("board: unknown tile kind")
	ErrLandElementUnknown = errors.New("board: unknown land element")
	// 幅・高さが studio_rules の範囲の外
	ErrSizeOutOfRange = errors.New("board: size is out of range")
	// 範囲の下限・上限が 1 未満、または上限が下限未満
	ErrSizeRangeInvalid = errors.New("board: size range is invalid")
	// 座標が負（格子の中かどうかは ValidateLayout が大きさと合わせて確かめる）
	ErrPositionNegative = errors.New("board: position is negative")
	// 既定のルールの決まり。目標の魔力・ラウンドの上限・サイコロの目の最小は 1 以上、開始時の魔力・周回のボーナス・チェックポイントのボーナス・周回のボーナス（領地 1 つあたり）は 0 以上、
	// 目標の魔力は開始時の魔力より大きい、サイコロの目の最大は最小より大きい（最大と最小が同じだと毎回同じ数だけ進み、サイコロを振る意味が無くなるため。core#71・core#100）
	ErrTargetMagicTooSmall                    = errors.New("board: target magic is too small")
	ErrStartingMagicTooSmall                  = errors.New("board: starting magic is too small")
	ErrLapBonusTooSmall                       = errors.New("board: lap bonus is too small")
	ErrCheckpointBonusTooSmall                = errors.New("board: checkpoint bonus is too small")
	ErrTargetMagicNotGreaterThanStartingMagic = errors.New("board: target magic is not greater than starting magic")
	ErrRoundLimitTooSmall                     = errors.New("board: round limit is too small")
	ErrDiceMinTooSmall                        = errors.New("board: dice min is too small")
	ErrDiceMaxNotGreaterThanDiceMin           = errors.New("board: dice max is not greater than dice min")
	ErrBaseLandValueTooSmall                  = errors.New("board: base land value is too small")
	ErrLapBonusPerTerritoryTooSmall           = errors.New("board: lap bonus per territory is too small")
	// 公開したことがあるボードを削除しようとした
	ErrAlreadyPublished = errors.New("board: already published")
	// レイアウトの決まり（ValidateLayout）を守っていない。違反の一覧は *InvalidLayoutError
	ErrInvalidLayout = errors.New("board: invalid layout")
	// 使用可で公開するときの確かめを満たしていない。理由の一覧は *NotPublishableError
	ErrNotPublishable = errors.New("board: not publishable")
)

type InvalidLayoutError struct {
	Violations []LayoutViolation
}

func (e *InvalidLayoutError) Error() string {
	return fmt.Sprintf("%s: %d violations", ErrInvalidLayout, len(e.Violations))
}

func (e *InvalidLayoutError) Is(target error) bool {
	return target == ErrInvalidLayout
}

// 理由は 1 つ目で止めずにすべて持つ（画面で 1 つ直すたびに次の理由が出ないように）
type NotPublishableError struct {
	Problems []PublishProblem
}

func (e *NotPublishableError) Error() string {
	return ErrNotPublishable.Error()
}

func (e *NotPublishableError) Unwrap() error {
	return ErrNotPublishable
}
