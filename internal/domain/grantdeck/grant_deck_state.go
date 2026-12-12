package grantdeck

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type GrantDeckState interface {
	domain.State
	isGrantDeckState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredGrantDeck struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredGrantDeck) isGrantDeckState() {}

func (s UnregisteredGrantDeck) GetVersions() domain.Versions {
	return s.Versions
}

// 配布デッキの性能＝カードの構成（GrantDeckSpecTag の境界）。ライフサイクルの状態は持たない（GrantDeckLifecycle。core#223）。
// 名前は持たない（名簿から引く）。登録した人・日時も持たない（read model がイベントから作るため）
type GrantDeck struct {
	ID       ID
	PublicID uuid.UUID
	// 枚数が 0 のカードは持たない（DeckQuantity は 1 以上）
	Cards    map[card.ID]card.DeckQuantity
	Versions domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる（card.Card.Position と同じ）
	Position int64
}

func (GrantDeck) isGrantDeckState() {}

func (s GrantDeck) GetVersions() domain.Versions {
	return s.Versions
}

func (s GrantDeck) TotalCount() int {
	total := 0
	for _, quantity := range s.Cards {
		total += quantity.Int()
	}
	return total
}

// 配布デッキのライフサイクルの状態（GrantDeckLifecycleTag の境界）。カードの構成は持たない
type GrantDeckLifecycle struct {
	ID       ID
	Status   Status
	Versions domain.Versions
	// 意味は GrantDeck.Position と同じ
	Position int64
}

func (GrantDeckLifecycle) isGrantDeckState() {}

func (s GrantDeckLifecycle) GetVersions() domain.Versions {
	return s.Versions
}

// 削除した後も版と位置を持つ（削除の後の操作を、版の衝突ではなく「見つからない」にするため）。
// 削除のイベントは性能とライフサイクルの状態の両方のタグを持つので、どちらの境界で読んでもこの状態になる
type DeletedGrantDeck struct {
	ID       ID
	Versions domain.Versions
	Position int64
}

func (DeletedGrantDeck) isGrantDeckState() {}

func (s DeletedGrantDeck) GetVersions() domain.Versions {
	return s.Versions
}

// 登録する配布デッキの初期状態。登録のイベントは性能とライフサイクルの状態の両方を決めるので、2 つのタグの版 0 を持つ
func GrantDeckInitialState(grantDeckID ID) GrantDeckState {
	return UnregisteredGrantDeck{ID: grantDeckID, Versions: domain.NewVersions(GrantDeckSpecTag(grantDeckID), GrantDeckLifecycleTag(grantDeckID))}
}

// 性能を読むときの初期状態（EvolveGrantDeck に渡す）
func GrantDeckSpecInitialState(grantDeckID ID) GrantDeckState {
	return UnregisteredGrantDeck{ID: grantDeckID, Versions: domain.NewVersions(GrantDeckSpecTag(grantDeckID))}
}

// ライフサイクルの状態を読むときの初期状態（EvolveGrantDeckLifecycle に渡す）
func GrantDeckLifecycleInitialState(grantDeckID ID) GrantDeckState {
	return UnregisteredGrantDeck{ID: grantDeckID, Versions: domain.NewVersions(GrantDeckLifecycleTag(grantDeckID))}
}
