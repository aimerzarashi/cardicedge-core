package studiorule

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type StudioRuleState interface {
	domain.State
	isStudioRuleState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredStudioRule struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredStudioRule) isStudioRuleState() {}

func (s UnregisteredStudioRule) GetVersions() domain.Versions {
	return s.Versions
}

// ルールのボードの spec（StudioRuleBoardSpecTag の境界）
type StudioRuleBoardSpec struct {
	ID       ID
	PublicID uuid.UUID
	Spec     BoardSpec
	Versions domain.Versions
	// 最後に当てたイベントの位置。画面が見た時点（revision）より後かを比べる
	Position int64
}

func (StudioRuleBoardSpec) isStudioRuleState() {}

func (s StudioRuleBoardSpec) GetVersions() domain.Versions {
	return s.Versions
}

// 登録するルールの初期状態。登録のイベントはライフサイクルとボードの spec を決めるので、2 つのタグの版 0 を持つ
func StudioRuleInitialState(studioRuleID ID) StudioRuleState {
	return UnregisteredStudioRule{
		ID: studioRuleID, Versions: domain.NewVersions(StudioRuleLifecycleTag(studioRuleID), StudioRuleBoardSpecTag(studioRuleID)),
	}
}

// ボードの spec を読むときの初期状態（EvolveStudioRuleBoardSpec に渡す）
func StudioRuleBoardSpecInitialState(studioRuleID ID) StudioRuleState {
	return UnregisteredStudioRule{ID: studioRuleID, Versions: domain.NewVersions(StudioRuleBoardSpecTag(studioRuleID))}
}
