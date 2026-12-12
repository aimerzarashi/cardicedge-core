package boundary

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

// studio のルール 1 つのボードの spec の境界。登録されていなければ studiorule.ErrStudioRuleNotFound
func StudioRuleBoardSpec(studioRuleID studiorule.ID) Boundary[studiorule.StudioRuleBoardSpec] {
	return Boundary[studiorule.StudioRuleBoardSpec]{
		tags: []domain.Tag{studiorule.StudioRuleBoardSpecTag(studioRuleID)},
		evolve: func(events []domain.RecordedEvent) (studiorule.StudioRuleBoardSpec, error) {
			state, err := studiorule.EvolveStudioRuleBoardSpec(studiorule.StudioRuleBoardSpecInitialState(studioRuleID), events)
			if err != nil {
				return studiorule.StudioRuleBoardSpec{}, err
			}
			current, ok := state.(studiorule.StudioRuleBoardSpec)
			if !ok {
				return studiorule.StudioRuleBoardSpec{}, studiorule.ErrStudioRuleNotFound
			}
			return current, nil
		},
		position: func(state studiorule.StudioRuleBoardSpec) int64 { return state.Position },
	}
}
