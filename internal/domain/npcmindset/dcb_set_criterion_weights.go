package npcmindset

import (
	"maps"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 採点基準ごとの重み。基準のすべてを持つ。足りない・余分・知らない基準は ErrCriterionWeightsMismatch
type SetCriterionWeightsCommand struct {
	NPCMindsetID        ID
	CriterionWeights    CriterionWeights
	ChangedByOperatorID operator.ID
}

// 書くのは採点基準ごとの重みのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る。
// 行動の種類ごとの重みのタグは読まない（理由は SetActionWeightsCommand と同じ）
func (c SetCriterionWeightsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.NPCMindsetID), CriterionWeightsSpecTag(c.NPCMindsetID)}
}

func (c SetCriterionWeightsCommand) ReferenceTags() []domain.Tag {
	return nil
}

type SetCriterionWeightsState struct {
	Lifecycle        Lifecycle
	CriterionWeights CriterionWeights
}

func (c SetCriterionWeightsCommand) Evolve(events []domain.RecordedEvent) (SetCriterionWeightsState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCMindsetID, events)
	if err != nil {
		return SetCriterionWeightsState{}, err
	}
	weights, weightsErr := evolveCriterionWeights(c.NPCMindsetID, events)
	return SetCriterionWeightsState{Lifecycle: lifecycle, CriterionWeights: weights}, weightsErr
}

// 状態を見ない理由は SetActionWeightsCommand と同じ
func (c SetCriterionWeightsCommand) Decide(state SetCriterionWeightsState, now time.Time) ([]domain.Event, error) {
	if _, err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if !c.CriterionWeights.complete() {
		return nil, ErrCriterionWeightsMismatch
	}
	if maps.Equal(state.CriterionWeights, c.CriterionWeights) {
		return nil, nil
	}
	event := &CriterionWeightsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCMindsetID:        c.NPCMindsetID,
		CriterionWeights:    maps.Clone(c.CriterionWeights),
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
