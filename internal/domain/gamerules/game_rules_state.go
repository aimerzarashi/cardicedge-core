package gamerules

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type GameRulesState interface {
	domain.State
	isGameRulesState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredGameRules struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredGameRules) isGameRulesState() {}

func (s UnregisteredGameRules) GetVersions() domain.Versions {
	return s.Versions
}

type GameRules struct {
	ID       ID
	PublicID uuid.UUID
	Rules    Rules
	Versions domain.Versions
}

func (GameRules) isGameRulesState() {}

func (s GameRules) GetVersions() domain.Versions {
	return s.Versions
}

// 新しいルールは、自分のタグの版 0 から始まる
func GameRulesInitialState(gameRulesID ID) GameRulesState {
	return UnregisteredGameRules{ID: gameRulesID, Versions: domain.NewVersions(GameRulesTag(gameRulesID))}
}
