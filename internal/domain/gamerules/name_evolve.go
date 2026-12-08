package gamerules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無く、最初のイベントがどのルールのものかも決まっていないため。
// loaded のうち、名前のタグと、それを持つイベントだけを集める
// （複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveGameRulesName(loaded domain.Loaded) (GameRulesNameState, error) {
	state := GameRulesNameState{Users: map[string]ID{}, Versions: domain.NewVersions()}
	for tag, version := range loaded.Versions {
		if tag.Type == gameRulesNameTagType {
			state.Versions[tag] = version
		}
	}
	for _, event := range loaded.Events {
		if !domain.HasTagOfType(event, gameRulesNameTagType) {
			continue
		}
		switch e := event.(type) {
		case *GameRulesNameRegisteredEvent:
			key := domain.NormalizeName(e.Name.String())
			// 名簿の判定を通らずに同じ名前で 2 つ目が入るのは、壊れた記録
			if _, used := state.Users[key]; used {
				return GameRulesNameState{}, ErrInvalidGameRulesNameState
			}
			state.Users[key] = e.GameRulesID
		default:
			return GameRulesNameState{}, ErrInvalidGameRulesNameState
		}
	}
	return state, nil
}
