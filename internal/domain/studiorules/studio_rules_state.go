package studiorules

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type StudioRulesState interface {
	domain.State
	isStudioRulesState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredStudioRules struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredStudioRules) isStudioRulesState() {}

func (s UnregisteredStudioRules) GetVersions() domain.Versions {
	return s.Versions
}

type StudioRules struct {
	ID       ID
	PublicID uuid.UUID
	Rules    Rules
	Versions domain.Versions
}

func (StudioRules) isStudioRulesState() {}

func (s StudioRules) GetVersions() domain.Versions {
	return s.Versions
}

// 新しいルールは、自分のタグの版 0 から始まる
func StudioRulesInitialState(studioRulesID ID) StudioRulesState {
	return UnregisteredStudioRules{ID: studioRulesID, Versions: domain.NewVersions(StudioRulesTag(studioRulesID))}
}
