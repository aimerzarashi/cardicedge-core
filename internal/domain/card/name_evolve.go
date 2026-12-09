package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、名簿には始まりが無く、最初のイベントがどのカードのものかも決まっていないため。
// name は Load で読んだ名前（イベントが無くても、そのタグを版 0 で Save に渡すため）。
// 読んだイベントのうち、名前のタグを持つものだけを集める（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveCardName(name Name, events []domain.RecordedEvent) (CardNameState, error) {
	state := CardNameState{Users: map[string]ID{}, Versions: domain.NewVersions(CardNameTag(name))}
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, cardNameTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *CardNameRegisteredEvent:
			key := domain.NormalizeName(e.Name.String())
			// 名簿の判定を通らずに同じ名前で 2 つ目が入るのは、壊れた記録
			if _, used := state.Users[key]; used {
				return CardNameState{}, ErrInvalidCardNameState
			}
			state.Users[key] = e.CardID
		default:
			return CardNameState{}, ErrInvalidCardNameState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	return state, nil
}
