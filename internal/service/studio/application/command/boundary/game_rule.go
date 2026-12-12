package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

// ゲーム全体のルール 1 つのプレイヤーの spec の境界。登録されていなければ gamerule.ErrGameRuleNotFound
func GameRulePlayerSpec(gameRuleID gamerule.ID) Boundary[gamerule.GameRulePlayerSpec] {
	return Boundary[gamerule.GameRulePlayerSpec]{
		tags: []domain.Tag{gamerule.GameRulePlayerSpecTag(gameRuleID)},
		evolve: func(events []domain.RecordedEvent) (gamerule.GameRulePlayerSpec, error) {
			state, err := gamerule.EvolveGameRulePlayerSpec(gamerule.GameRulePlayerSpecInitialState(gameRuleID), events)
			if err != nil {
				return gamerule.GameRulePlayerSpec{}, err
			}
			current, ok := state.(gamerule.GameRulePlayerSpec)
			if !ok {
				return gamerule.GameRulePlayerSpec{}, gamerule.ErrGameRuleNotFound
			}
			return current, nil
		},
		position: func(state gamerule.GameRulePlayerSpec) int64 { return state.Position },
	}
}

// ゲーム全体のルール 1 つの対戦の spec の境界。登録されていなければ gamerule.ErrGameRuleNotFound
func GameRuleMatchSpec(gameRuleID gamerule.ID) Boundary[gamerule.GameRuleMatchSpec] {
	return Boundary[gamerule.GameRuleMatchSpec]{
		tags: []domain.Tag{gamerule.GameRuleMatchSpecTag(gameRuleID)},
		evolve: func(events []domain.RecordedEvent) (gamerule.GameRuleMatchSpec, error) {
			state, err := gamerule.EvolveGameRuleMatchSpec(gamerule.GameRuleMatchSpecInitialState(gameRuleID), events)
			if err != nil {
				return gamerule.GameRuleMatchSpec{}, err
			}
			current, ok := state.(gamerule.GameRuleMatchSpec)
			if !ok {
				return gamerule.GameRuleMatchSpec{}, gamerule.ErrGameRuleNotFound
			}
			return current, nil
		},
		position: func(state gamerule.GameRuleMatchSpec) int64 { return state.Position },
	}
}
