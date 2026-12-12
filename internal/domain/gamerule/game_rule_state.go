package gamerule

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type GameRuleState interface {
	domain.State
	isGameRuleState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredGameRule struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredGameRule) isGameRuleState() {}

func (s UnregisteredGameRule) GetVersions() domain.Versions {
	return s.Versions
}

// ルールのプレイヤーの spec（GameRulePlayerSpecTag の境界）
type GameRulePlayerSpec struct {
	ID       ID
	PublicID uuid.UUID
	Spec     PlayerSpec
	Versions domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる
	Position int64
}

func (GameRulePlayerSpec) isGameRuleState() {}

func (s GameRulePlayerSpec) GetVersions() domain.Versions {
	return s.Versions
}

// ルールの対戦の spec（GameRuleMatchSpecTag の境界）
type GameRuleMatchSpec struct {
	ID       ID
	PublicID uuid.UUID
	Spec     MatchSpec
	Versions domain.Versions
	// 意味は GameRulePlayerSpec.Position と同じ
	Position int64
}

func (GameRuleMatchSpec) isGameRuleState() {}

func (s GameRuleMatchSpec) GetVersions() domain.Versions {
	return s.Versions
}

// 登録するルールの初期状態。登録のイベントはライフサイクルと 2 つの spec を決めるので、3 つのタグの版 0 を持つ
func GameRuleInitialState(gameRuleID ID) GameRuleState {
	return UnregisteredGameRule{
		ID:       gameRuleID,
		Versions: domain.NewVersions(GameRuleLifecycleTag(gameRuleID), GameRulePlayerSpecTag(gameRuleID), GameRuleMatchSpecTag(gameRuleID)),
	}
}

// プレイヤーの spec を読むときの初期状態（EvolveGameRulePlayerSpec に渡す）
func GameRulePlayerSpecInitialState(gameRuleID ID) GameRuleState {
	return UnregisteredGameRule{ID: gameRuleID, Versions: domain.NewVersions(GameRulePlayerSpecTag(gameRuleID))}
}

// 対戦の spec を読むときの初期状態（EvolveGameRuleMatchSpec に渡す）
func GameRuleMatchSpecInitialState(gameRuleID ID) GameRuleState {
	return UnregisteredGameRule{ID: gameRuleID, Versions: domain.NewVersions(GameRuleMatchSpecTag(gameRuleID))}
}
