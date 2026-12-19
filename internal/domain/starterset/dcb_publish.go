package starterset

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開中にする（準備中・使用不可から）。公開中なら何も変えない
type PublishCommand struct {
	StarterSetID          ID
	PublishedByOperatorID operator.ID
}

// 画面の revision と比べるのは、このスターターセットのライフサイクルのタグだけ
// （ほかのスターターセットの公開・使用不可で、画面が見たこのスターターセットを古くしないため）
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StarterSetID)}
}

// 公開の枠のタグには、すべてのスターターセットの公開・使用不可が載るので、画面の revision と比べない。
// 読むのは、今公開中のセットを数えて上限を確かめるため。公開のイベントがこのタグも書くので、保存の条件の Write に入り、
// 同時の公開・使用不可と衝突して、読み直して判断し直す
func (c PublishCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag()}
}

type PublishState struct {
	Lifecycle Lifecycle
	// 今公開中のスターターセット（公開した順）。ほかのスターターセットも含む
	PublishedStarterSetIDs []ID
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return PublishState{}, err
	}
	published, publishedErr := evolvePublished(events)
	if publishedErr != nil {
		return PublishState{}, publishedErr
	}
	return PublishState{Lifecycle: lifecycle, PublishedStarterSetIDs: published}, nil
}

// 公開に満たす中身の条件は持たない（解放するプリセットデッキが要るかは使うとき（配布の流れ）に確かめる。core#227 の決定 H）。
// 公開中は同時に MaxPublished までで、公開の枠（すべてのスターターセットの公開と使用不可）を読んで確かめる（決定 J）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	registered, lifecycleErr := requireRegistered(state.Lifecycle)
	if lifecycleErr != nil {
		return nil, lifecycleErr
	}
	_, changed, err := registered.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	if len(state.PublishedStarterSetIDs) >= MaxPublished {
		return nil, ErrLimitReached
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		StarterSetID:          c.StarterSetID,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
