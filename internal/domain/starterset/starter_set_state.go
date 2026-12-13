package starterset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type StarterSetState interface {
	domain.State
	isStarterSetState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredStarterSet struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredStarterSet) isStarterSetState() {}

func (s UnregisteredStarterSet) GetVersions() domain.Versions {
	return s.Versions
}

// スターターセットの配るデッキ（StarterSetGrantDecksSpecTag の境界）。解放するボード・NPC のアバター・ライフサイクルの状態は持たない（別の境界。core#227）。
// 名前は持たない（名簿から引く）。登録した人・日時も持たない（read model がイベントから作るため）
type StarterSetGrantDecks struct {
	ID       ID
	PublicID uuid.UUID
	// 割り当てた順。Decide が今の一覧と比べて、外したもの・割り当てたものを出すために持つ
	GrantDeckIDs []grantdeck.ID
	Versions     domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる（card.Card.Position と同じ）
	Position int64
}

func (StarterSetGrantDecks) isStarterSetState() {}

func (s StarterSetGrantDecks) GetVersions() domain.Versions {
	return s.Versions
}

// スターターセットの解放するボード（StarterSetUnlockBoardsSpecTag の境界）
type StarterSetUnlockBoards struct {
	ID ID
	// 割り当てた順（StarterSetGrantDecks.GrantDeckIDs と同じ理由で持つ）
	BoardIDs []board.ID
	Versions domain.Versions
	// 意味は StarterSetGrantDecks.Position と同じ
	Position int64
}

func (StarterSetUnlockBoards) isStarterSetState() {}

func (s StarterSetUnlockBoards) GetVersions() domain.Versions {
	return s.Versions
}

// スターターセットの解放する NPC のアバター（StarterSetUnlockNPCAvatarsSpecTag の境界）
type StarterSetUnlockNPCAvatars struct {
	ID ID
	// 割り当てた順（StarterSetGrantDecks.GrantDeckIDs と同じ理由で持つ）
	NPCAvatarIDs []npcavatar.ID
	Versions     domain.Versions
	// 意味は StarterSetGrantDecks.Position と同じ
	Position int64
}

func (StarterSetUnlockNPCAvatars) isStarterSetState() {}

func (s StarterSetUnlockNPCAvatars) GetVersions() domain.Versions {
	return s.Versions
}

// スターターセットのライフサイクルの状態（StarterSetLifecycleTag の境界）
type StarterSetLifecycle struct {
	ID       ID
	Status   Status
	Versions domain.Versions
	// 意味は StarterSetGrantDecks.Position と同じ
	Position int64
}

func (StarterSetLifecycle) isStarterSetState() {}

func (s StarterSetLifecycle) GetVersions() domain.Versions {
	return s.Versions
}

// 削除した後も版と位置を持つ（削除の後の操作を、版の衝突ではなく「見つからない」にするため）。
// 削除のイベントは割り当て・ライフサイクルの状態のすべてのタグを持つので、どの境界で読んでもこの状態になる
type DeletedStarterSet struct {
	ID       ID
	Versions domain.Versions
	Position int64
}

func (DeletedStarterSet) isStarterSetState() {}

func (s DeletedStarterSet) GetVersions() domain.Versions {
	return s.Versions
}

// 登録するスターターセットの初期状態。登録のイベントは 3 つの割り当てとライフサイクルの状態を決めるので、4 つのタグの版 0 を持つ
func StarterSetInitialState(starterSetID ID) StarterSetState {
	return UnregisteredStarterSet{ID: starterSetID, Versions: domain.NewVersions(
		StarterSetGrantDecksSpecTag(starterSetID), StarterSetUnlockBoardsSpecTag(starterSetID),
		StarterSetUnlockNPCAvatarsSpecTag(starterSetID), StarterSetLifecycleTag(starterSetID),
	)}
}

// 配るデッキを読むときの初期状態（EvolveStarterSetGrantDecks に渡す）
func StarterSetGrantDecksInitialState(starterSetID ID) StarterSetState {
	return UnregisteredStarterSet{ID: starterSetID, Versions: domain.NewVersions(StarterSetGrantDecksSpecTag(starterSetID))}
}

// 解放するボードを読むときの初期状態（EvolveStarterSetUnlockBoards に渡す）
func StarterSetUnlockBoardsInitialState(starterSetID ID) StarterSetState {
	return UnregisteredStarterSet{ID: starterSetID, Versions: domain.NewVersions(StarterSetUnlockBoardsSpecTag(starterSetID))}
}

// 解放する NPC のアバターを読むときの初期状態（EvolveStarterSetUnlockNPCAvatars に渡す）
func StarterSetUnlockNPCAvatarsInitialState(starterSetID ID) StarterSetState {
	return UnregisteredStarterSet{ID: starterSetID, Versions: domain.NewVersions(StarterSetUnlockNPCAvatarsSpecTag(starterSetID))}
}

// ライフサイクルの状態を読むときの初期状態（EvolveStarterSetLifecycle に渡す）
func StarterSetLifecycleInitialState(starterSetID ID) StarterSetState {
	return UnregisteredStarterSet{ID: starterSetID, Versions: domain.NewVersions(StarterSetLifecycleTag(starterSetID))}
}
