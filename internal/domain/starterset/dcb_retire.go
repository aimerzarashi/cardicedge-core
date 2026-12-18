package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 使用不可にする。すでに使用不可なら何も変えない
type RetireCommand struct {
	StarterSetID        ID
	RetiredByOperatorID operator.ID
}

// 画面の revision と比べるのは、このスターターセットのライフサイクルのタグだけ（PublishCommand と同じ）
func (c RetireCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StarterSetID)}
}

// 使用不可のイベントも公開の枠のタグを書くので、読む（保存の条件にそのタグの版が要るため。理由は PublishCommand と同じ）
func (c RetireCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag()}
}

type RetireState struct {
	Lifecycle              Lifecycle
	PublishedStarterSetIDs []ID
}

func (c RetireCommand) Evolve(events []domain.RecordedEvent) (RetireState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return RetireState{}, err
	}
	published, publishedErr := evolvePublished(events)
	if publishedErr != nil {
		return RetireState{}, publishedErr
	}
	return RetireState{Lifecycle: lifecycle, PublishedStarterSetIDs: published}, nil
}

func (c RetireCommand) Decide(state RetireState, now time.Time) ([]domain.Event, error) {
	registered, lifecycleErr := requireRegistered(state.Lifecycle)
	if lifecycleErr != nil {
		return nil, lifecycleErr
	}
	_, changed, err := registered.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	if !slices.Contains(state.PublishedStarterSetIDs, c.StarterSetID) {
		return nil, ErrInvalidStarterSetPublicationState
	}
	event := &RetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		StarterSetID:        c.StarterSetID,
		RetiredByOperatorID: c.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}
