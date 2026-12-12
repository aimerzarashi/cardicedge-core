package board

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type BoardState interface {
	domain.State
	isBoardState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredBoard struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredBoard) isBoardState() {}

func (s UnregisteredBoard) GetVersions() domain.Versions {
	return s.Versions
}

// ボードのレイアウト（BoardLayoutSpecTag の境界）。既定のルール・ライフサイクルの状態は持たない（別の境界。core#226）。
// 名前は持たない（名簿から引く）。登録した人・日時も持たない（read model がイベントから作るため）
type BoardLayout struct {
	ID       ID
	PublicID uuid.UUID
	Layout   Layout
	Versions domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる（card.Card.Position と同じ）
	Position int64
}

func (BoardLayout) isBoardState() {}

func (s BoardLayout) GetVersions() domain.Versions {
	return s.Versions
}

// ボードの既定のルール（BoardDefaultRulesSpecTag の境界）
type BoardDefaultRules struct {
	ID           ID
	DefaultRules DefaultRules
	Versions     domain.Versions
	// 意味は BoardLayout.Position と同じ
	Position int64
}

func (BoardDefaultRules) isBoardState() {}

func (s BoardDefaultRules) GetVersions() domain.Versions {
	return s.Versions
}

// ボードのライフサイクルの状態（BoardLifecycleTag の境界）
type BoardLifecycle struct {
	ID       ID
	Status   Status
	Versions domain.Versions
	// 意味は BoardLayout.Position と同じ
	Position int64
}

func (BoardLifecycle) isBoardState() {}

func (s BoardLifecycle) GetVersions() domain.Versions {
	return s.Versions
}

// 削除した後も版と位置を持つ（削除の後の操作を、版の衝突ではなく「見つからない」にするため）。
// 削除のイベントはすべての境界のタグを持つので、どの境界で読んでもこの状態になる
type DeletedBoard struct {
	ID       ID
	Versions domain.Versions
	Position int64
}

func (DeletedBoard) isBoardState() {}

func (s DeletedBoard) GetVersions() domain.Versions {
	return s.Versions
}

// 登録するボードの初期状態。登録のイベントはレイアウト・既定のルール・ライフサイクルの状態を決めるので、3 つのタグの版 0 を持つ
func BoardInitialState(boardID ID) BoardState {
	return UnregisteredBoard{ID: boardID, Versions: domain.NewVersions(BoardLayoutSpecTag(boardID), BoardDefaultRulesSpecTag(boardID), BoardLifecycleTag(boardID))}
}

// レイアウトを読むときの初期状態（EvolveBoardLayout に渡す）
func BoardLayoutInitialState(boardID ID) BoardState {
	return UnregisteredBoard{ID: boardID, Versions: domain.NewVersions(BoardLayoutSpecTag(boardID))}
}

// 既定のルールを読むときの初期状態（EvolveBoardDefaultRules に渡す）
func BoardDefaultRulesInitialState(boardID ID) BoardState {
	return UnregisteredBoard{ID: boardID, Versions: domain.NewVersions(BoardDefaultRulesSpecTag(boardID))}
}

// ライフサイクルの状態を読むときの初期状態（EvolveBoardLifecycle に渡す）
func BoardLifecycleInitialState(boardID ID) BoardState {
	return UnregisteredBoard{ID: boardID, Versions: domain.NewVersions(BoardLifecycleTag(boardID))}
}
