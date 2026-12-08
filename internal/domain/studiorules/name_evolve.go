package studiorules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無く、最初のイベントがどのルールのものかも決まっていないため。
// loaded のうち、名前のタグと、それを持つイベントだけを集める
// （複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveStudioRulesName(loaded domain.Loaded) (StudioRulesNameState, error) {
	state := StudioRulesNameState{Users: map[string]ID{}, Versions: domain.NewVersions()}
	for tag, version := range loaded.Versions {
		if tag.Type == studioRulesNameTagType {
			state.Versions[tag] = version
		}
	}
	for _, event := range loaded.Events {
		if !domain.HasTagOfType(event, studioRulesNameTagType) {
			continue
		}
		switch e := event.(type) {
		case *StudioRulesNameRegisteredEvent:
			key := domain.NormalizeName(e.Name.String())
			// 名簿の判定を通らずに同じ名前で 2 つ目が入るのは、壊れた記録
			if _, used := state.Users[key]; used {
				return StudioRulesNameState{}, ErrInvalidStudioRulesNameState
			}
			state.Users[key] = e.StudioRulesID
		default:
			return StudioRulesNameState{}, ErrInvalidStudioRulesNameState
		}
	}
	return state, nil
}
