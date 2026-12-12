package npcmindset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type NPCMindsetState interface {
	domain.State
	isNPCMindsetState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredNPCMindset struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredNPCMindset) isNPCMindsetState() {}

func (s UnregisteredNPCMindset) GetVersions() domain.Versions {
	return s.Versions
}

// 思考パターンの行動の種類ごとの重み（NPCMindsetActionWeightsSpecTag の境界）。採点基準ごとの重み・ライフサイクルの状態は持たない（別の境界。core#226）。
// 名前は持たない（名簿から引く）。登録した人・日時も持たない（read model がイベントから作るため）
type NPCMindsetActionWeights struct {
	ID            ID
	PublicID      uuid.UUID
	ActionWeights ActionWeights
	Versions      domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる（card.Card.Position と同じ）
	Position int64
}

func (NPCMindsetActionWeights) isNPCMindsetState() {}

func (s NPCMindsetActionWeights) GetVersions() domain.Versions {
	return s.Versions
}

// 思考パターンの採点基準ごとの重み（NPCMindsetCriterionWeightsSpecTag の境界）
type NPCMindsetCriterionWeights struct {
	ID               ID
	CriterionWeights CriterionWeights
	Versions         domain.Versions
	// 意味は NPCMindsetActionWeights.Position と同じ
	Position int64
}

func (NPCMindsetCriterionWeights) isNPCMindsetState() {}

func (s NPCMindsetCriterionWeights) GetVersions() domain.Versions {
	return s.Versions
}

// 思考パターンのライフサイクルの状態（NPCMindsetLifecycleTag の境界）
type NPCMindsetLifecycle struct {
	ID       ID
	Status   Status
	Versions domain.Versions
	// 意味は NPCMindsetActionWeights.Position と同じ
	Position int64
}

func (NPCMindsetLifecycle) isNPCMindsetState() {}

func (s NPCMindsetLifecycle) GetVersions() domain.Versions {
	return s.Versions
}

// 削除した後も版と位置を持つ（削除の後の操作を、版の衝突ではなく「見つからない」にするため）。
// 削除のイベントはすべての境界のタグを持つので、どの境界で読んでもこの状態になる
type DeletedNPCMindset struct {
	ID       ID
	Versions domain.Versions
	Position int64
}

func (DeletedNPCMindset) isNPCMindsetState() {}

func (s DeletedNPCMindset) GetVersions() domain.Versions {
	return s.Versions
}

// 登録する思考パターンの初期状態。登録のイベントは 2 つの重みとライフサイクルの状態を決めるので、3 つのタグの版 0 を持つ
func NPCMindsetInitialState(npcMindsetID ID) NPCMindsetState {
	return UnregisteredNPCMindset{ID: npcMindsetID, Versions: domain.NewVersions(
		NPCMindsetActionWeightsSpecTag(npcMindsetID), NPCMindsetCriterionWeightsSpecTag(npcMindsetID), NPCMindsetLifecycleTag(npcMindsetID),
	)}
}

// 行動の種類ごとの重みを読むときの初期状態（EvolveNPCMindsetActionWeights に渡す）
func NPCMindsetActionWeightsInitialState(npcMindsetID ID) NPCMindsetState {
	return UnregisteredNPCMindset{ID: npcMindsetID, Versions: domain.NewVersions(NPCMindsetActionWeightsSpecTag(npcMindsetID))}
}

// 採点基準ごとの重みを読むときの初期状態（EvolveNPCMindsetCriterionWeights に渡す）
func NPCMindsetCriterionWeightsInitialState(npcMindsetID ID) NPCMindsetState {
	return UnregisteredNPCMindset{ID: npcMindsetID, Versions: domain.NewVersions(NPCMindsetCriterionWeightsSpecTag(npcMindsetID))}
}

// ライフサイクルの状態を読むときの初期状態（EvolveNPCMindsetLifecycle に渡す）
func NPCMindsetLifecycleInitialState(npcMindsetID ID) NPCMindsetState {
	return UnregisteredNPCMindset{ID: npcMindsetID, Versions: domain.NewVersions(NPCMindsetLifecycleTag(npcMindsetID))}
}
