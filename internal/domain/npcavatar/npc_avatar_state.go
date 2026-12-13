package npcavatar

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type NPCAvatarState interface {
	domain.State
	isNPCAvatarState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredNPCAvatar struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredNPCAvatar) isNPCAvatarState() {}

func (s UnregisteredNPCAvatar) GetVersions() domain.Versions {
	return s.Versions
}

// NPC のアバターの使うデッキ（NPCAvatarDecksSpecTag の境界）。使う思考パターン・ライフサイクルの状態は持たない（別の境界。core#226）。
// 名前は持たない（名簿から引く）。登録した人・日時も持たない（read model がイベントから作るため）
type NPCAvatarDecks struct {
	ID       ID
	PublicID uuid.UUID
	// 割り当てた順。Decide が今の一覧と比べて、外したもの・割り当てたものを出すために持つ
	NPCDeckIDs []npcdeck.ID
	Versions   domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる（card.Card.Position と同じ）
	Position int64
}

func (NPCAvatarDecks) isNPCAvatarState() {}

func (s NPCAvatarDecks) GetVersions() domain.Versions {
	return s.Versions
}

// NPC のアバターの使う思考パターン（NPCAvatarMindsetsSpecTag の境界）
type NPCAvatarMindsets struct {
	ID ID
	// 割り当てた順（NPCAvatarDecks.NPCDeckIDs と同じ理由で持つ）
	NPCMindsetIDs []npcmindset.ID
	Versions      domain.Versions
	// 意味は NPCAvatarDecks.Position と同じ
	Position int64
}

func (NPCAvatarMindsets) isNPCAvatarState() {}

func (s NPCAvatarMindsets) GetVersions() domain.Versions {
	return s.Versions
}

// NPC のアバターのライフサイクルの状態（NPCAvatarLifecycleTag の境界）
type NPCAvatarLifecycle struct {
	ID       ID
	Status   Status
	Versions domain.Versions
	// 意味は NPCAvatarDecks.Position と同じ
	Position int64
}

func (NPCAvatarLifecycle) isNPCAvatarState() {}

func (s NPCAvatarLifecycle) GetVersions() domain.Versions {
	return s.Versions
}

// 削除した後も版と位置を持つ（削除の後の操作を、版の衝突ではなく「見つからない」にするため）。
// 削除のイベントはすべての境界のタグを持つので、どの境界で読んでもこの状態になる
type DeletedNPCAvatar struct {
	ID       ID
	Versions domain.Versions
	Position int64
}

func (DeletedNPCAvatar) isNPCAvatarState() {}

func (s DeletedNPCAvatar) GetVersions() domain.Versions {
	return s.Versions
}

// 登録する NPC のアバターの初期状態。登録のイベントは使うデッキ・使う思考パターン・ライフサイクルの状態を決めるので、3 つのタグの版 0 を持つ
func NPCAvatarInitialState(npcAvatarID ID) NPCAvatarState {
	return UnregisteredNPCAvatar{ID: npcAvatarID, Versions: domain.NewVersions(
		NPCAvatarDecksSpecTag(npcAvatarID), NPCAvatarMindsetsSpecTag(npcAvatarID), NPCAvatarLifecycleTag(npcAvatarID),
	)}
}

// 使うデッキを読むときの初期状態（EvolveNPCAvatarDecks に渡す）
func NPCAvatarDecksInitialState(npcAvatarID ID) NPCAvatarState {
	return UnregisteredNPCAvatar{ID: npcAvatarID, Versions: domain.NewVersions(NPCAvatarDecksSpecTag(npcAvatarID))}
}

// 使う思考パターンを読むときの初期状態（EvolveNPCAvatarMindsets に渡す）
func NPCAvatarMindsetsInitialState(npcAvatarID ID) NPCAvatarState {
	return UnregisteredNPCAvatar{ID: npcAvatarID, Versions: domain.NewVersions(NPCAvatarMindsetsSpecTag(npcAvatarID))}
}

// ライフサイクルの状態を読むときの初期状態（EvolveNPCAvatarLifecycle に渡す）
func NPCAvatarLifecycleInitialState(npcAvatarID ID) NPCAvatarState {
	return UnregisteredNPCAvatar{ID: npcAvatarID, Versions: domain.NewVersions(NPCAvatarLifecycleTag(npcAvatarID))}
}
