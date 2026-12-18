package npcmindset

import (
	"maps"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 入力は「この重みにする」で、種類のすべてを持つ。足りない・余分・知らない種類は ErrActionWeightsMismatch。
// 値の範囲は Weight の生成関数が確かめる
type SetActionWeightsCommand struct {
	NPCMindsetID        ID
	ActionWeights       ActionWeights
	ChangedByOperatorID operator.ID
}

// 書くのは行動の種類ごとの重みのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る。
// 採点基準ごとの重みのタグは読まない（互いに衝突させず、互いの revision も古くしないため）
func (c SetActionWeightsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.NPCMindsetID), ActionWeightsSpecTag(c.NPCMindsetID)}
}

func (c SetActionWeightsCommand) ReferenceTags() []domain.Tag {
	return nil
}

type SetActionWeightsState struct {
	Lifecycle     Lifecycle
	ActionWeights ActionWeights
}

func (c SetActionWeightsCommand) Evolve(events []domain.RecordedEvent) (SetActionWeightsState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCMindsetID, events)
	if err != nil {
		return SetActionWeightsState{}, err
	}
	weights, weightsErr := evolveActionWeights(c.NPCMindsetID, events)
	return SetActionWeightsState{Lifecycle: lifecycle, ActionWeights: weights}, weightsErr
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。公開中の重みを変えても、
// 始めた対戦は始めるときに写した重みで進む。2026-12-12 オーナー。core#226）。
// 同じ重みなら、画面の revision を古くしないためにイベントを作らない
func (c SetActionWeightsCommand) Decide(state SetActionWeightsState, now time.Time) ([]domain.Event, error) {
	if _, err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if !c.ActionWeights.complete() {
		return nil, ErrActionWeightsMismatch
	}
	if maps.Equal(state.ActionWeights, c.ActionWeights) {
		return nil, nil
	}
	event := &ActionWeightsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCMindsetID:        c.NPCMindsetID,
		ActionWeights:       maps.Clone(c.ActionWeights),
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
