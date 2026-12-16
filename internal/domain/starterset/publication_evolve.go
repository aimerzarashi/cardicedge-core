package starterset

import (
	"slices"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func EvolveStarterSetPublish(starterSetID ID, events []domain.RecordedEvent) (StarterSetPublishState, error) {
	status, err := existingStatus(starterSetID, events)
	if err != nil {
		return StarterSetPublishState{}, err
	}
	published, err := evolvePublished(events)
	if err != nil {
		return StarterSetPublishState{}, err
	}
	return StarterSetPublishState{Status: status, PublishedStarterSetIDs: published}, nil
}

func EvolveStarterSetRetire(starterSetID ID, events []domain.RecordedEvent) (StarterSetRetireState, error) {
	status, err := existingStatus(starterSetID, events)
	if err != nil {
		return StarterSetRetireState{}, err
	}
	published, err := evolvePublished(events)
	if err != nil {
		return StarterSetRetireState{}, err
	}
	return StarterSetRetireState{Status: status, PublishedStarterSetIDs: published}, nil
}

// 公開の枠のタグを持つイベントを順に当てて、今公開中のスターターセットを作る（すべてのスターターセットの公開・使用不可が並ぶ）
func evolvePublished(events []domain.RecordedEvent) ([]ID, error) {
	var published []ID
	tag := StarterSetPublicationTag()
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *StarterSetPublishedEvent:
			// 公開中にもう一度公開するときはイベントを作らないので、公開中のセットの公開が並ぶのは壊れた記録
			if slices.Contains(published, e.StarterSetID) {
				return nil, ErrInvalidStarterSetPublicationState
			}
			published = append(slices.Clone(published), e.StarterSetID)
		case *StarterSetRetiredEvent:
			if !slices.Contains(published, e.StarterSetID) {
				return nil, ErrInvalidStarterSetPublicationState
			}
			published = slices.DeleteFunc(slices.Clone(published), func(id ID) bool { return id == e.StarterSetID })
		default:
			return nil, ErrInvalidStarterSetPublicationState
		}
	}
	return published, nil
}
