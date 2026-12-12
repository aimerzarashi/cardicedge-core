package npcdeck

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type NPCDeckState interface {
	domain.State
	isNPCDeckState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredNPCDeck struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredNPCDeck) isNPCDeckState() {}

func (s UnregisteredNPCDeck) GetVersions() domain.Versions {
	return s.Versions
}

// NPC のデッキの性能＝カードの構成（NPCDeckSpecTag の境界）。ライフサイクルの状態は持たない（NPCDeckLifecycle。core#223）。
// 名前は持たない（名簿から引く）。登録した人・日時も持たない（read model がイベントから作るため）
type NPCDeck struct {
	ID       ID
	PublicID uuid.UUID
	// 枚数が 0 のカードは持たない（DeckQuantity は 1 以上）
	Cards    map[card.ID]card.DeckQuantity
	Versions domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる（card.Card.Position と同じ）
	Position int64
}

func (NPCDeck) isNPCDeckState() {}

func (s NPCDeck) GetVersions() domain.Versions {
	return s.Versions
}

func (s NPCDeck) TotalCount() int {
	total := 0
	for _, quantity := range s.Cards {
		total += quantity.Int()
	}
	return total
}

// NPC のデッキのライフサイクルの状態（NPCDeckLifecycleTag の境界）。カードの構成は持たない
type NPCDeckLifecycle struct {
	ID       ID
	Status   Status
	Versions domain.Versions
	// 意味は NPCDeck.Position と同じ
	Position int64
}

func (NPCDeckLifecycle) isNPCDeckState() {}

func (s NPCDeckLifecycle) GetVersions() domain.Versions {
	return s.Versions
}

// 削除した後も版と位置を持つ（削除の後の操作を、版の衝突ではなく「見つからない」にするため）。
// 削除のイベントは性能とライフサイクルの状態の両方のタグを持つので、どちらの境界で読んでもこの状態になる
type DeletedNPCDeck struct {
	ID       ID
	Versions domain.Versions
	Position int64
}

func (DeletedNPCDeck) isNPCDeckState() {}

func (s DeletedNPCDeck) GetVersions() domain.Versions {
	return s.Versions
}

// 登録するNPC のデッキの初期状態。登録のイベントは性能とライフサイクルの状態の両方を決めるので、2 つのタグの版 0 を持つ
func NPCDeckInitialState(npcDeckID ID) NPCDeckState {
	return UnregisteredNPCDeck{ID: npcDeckID, Versions: domain.NewVersions(NPCDeckSpecTag(npcDeckID), NPCDeckLifecycleTag(npcDeckID))}
}

// 性能を読むときの初期状態（EvolveNPCDeck に渡す）
func NPCDeckSpecInitialState(npcDeckID ID) NPCDeckState {
	return UnregisteredNPCDeck{ID: npcDeckID, Versions: domain.NewVersions(NPCDeckSpecTag(npcDeckID))}
}

// ライフサイクルの状態を読むときの初期状態（EvolveNPCDeckLifecycle に渡す）
func NPCDeckLifecycleInitialState(npcDeckID ID) NPCDeckState {
	return UnregisteredNPCDeck{ID: npcDeckID, Versions: domain.NewVersions(NPCDeckLifecycleTag(npcDeckID))}
}
