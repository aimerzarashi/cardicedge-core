package starterset

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態を受け取らないのは、公開の枠には始まりが無いため。読んだイベントのうち、公開の枠のタグを持つものだけを集める
func EvolveStarterSetPublication(events []domain.RecordedEvent) (StarterSetPublicationState, error) {
	state := StarterSetPublicationState{Versions: domain.NewVersions(StarterSetPublicationTag())}
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, starterSetPublicationTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *StarterSetPublishedEvent:
			// 公開中にもう一度公開するときはイベントを作らないので、公開中のセットの公開が並ぶのは壊れた記録
			if slices.Contains(state.PublishedStarterSetIDs, e.StarterSetID) {
				return StarterSetPublicationState{}, ErrInvalidStarterSetPublicationState
			}
			state.PublishedStarterSetIDs = append(slices.Clone(state.PublishedStarterSetIDs), e.StarterSetID)
		case *StarterSetRetiredEvent:
			if !slices.Contains(state.PublishedStarterSetIDs, e.StarterSetID) {
				return StarterSetPublicationState{}, ErrInvalidStarterSetPublicationState
			}
			state.PublishedStarterSetIDs = slices.DeleteFunc(slices.Clone(state.PublishedStarterSetIDs), func(id ID) bool { return id == e.StarterSetID })
		default:
			return StarterSetPublicationState{}, ErrInvalidStarterSetPublicationState
		}
		state.Versions = state.Versions.Refresh(recorded.Tags)
	}
	return state, nil
}
