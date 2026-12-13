package npcmindset

import (
	"maps"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 変えても同じになる操作（同じ重み・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

func DecideNPCMindsetRegister(state NPCMindsetState, cmd NPCMindsetRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredNPCMindset)
	if !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	event := &NPCMindsetRegisteredEvent{
		EventMeta: domain.NewEventMeta(now), NPCMindsetID: s.ID, PublicID: cmd.PublicID,
		ActionWeights: DefaultActionWeights(), CriterionWeights: DefaultCriterionWeights(), RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。公開中の重みを変えても、
// 始めた対戦は始めるときに写した重みで進む。2026-12-12 オーナー。core#226）
func DecideNPCMindsetSetActionWeights(state NPCMindsetState, cmd NPCMindsetSetActionWeightsCommand, now time.Time) ([]domain.Event, error) {
	mindset, ok := state.(NPCMindsetActionWeights)
	if !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	if !cmd.ActionWeights.complete() {
		return nil, ErrActionWeightsMismatch
	}
	if maps.Equal(mindset.ActionWeights, cmd.ActionWeights) {
		return nil, nil
	}
	event := &NPCMindsetActionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(now), NPCMindsetID: mindset.ID, ActionWeights: maps.Clone(cmd.ActionWeights), ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 状態を見ない理由は DecideNPCMindsetSetActionWeights と同じ
func DecideNPCMindsetSetCriterionWeights(state NPCMindsetState, cmd NPCMindsetSetCriterionWeightsCommand, now time.Time) ([]domain.Event, error) {
	mindset, ok := state.(NPCMindsetCriterionWeights)
	if !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	if !cmd.CriterionWeights.complete() {
		return nil, ErrCriterionWeightsMismatch
	}
	if maps.Equal(mindset.CriterionWeights, cmd.CriterionWeights) {
		return nil, nil
	}
	event := &NPCMindsetCriterionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(now), NPCMindsetID: mindset.ID, CriterionWeights: maps.Clone(cmd.CriterionWeights), ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 公開に満たす条件は無い（重みはどの値でも NPC が選べる）
func DecideNPCMindsetPublish(state NPCMindsetState, cmd NPCMindsetPublishCommand, now time.Time) ([]domain.Event, error) {
	mindset, ok := state.(NPCMindsetLifecycle)
	if !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	_, changed, err := mindset.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCMindsetPublishedEvent{EventMeta: domain.NewEventMeta(now), NPCMindsetID: mindset.ID, PublishedByOperatorID: cmd.PublishedByOperatorID}
	return []domain.Event{event}, nil
}

func DecideNPCMindsetRetire(state NPCMindsetState, cmd NPCMindsetRetireCommand, now time.Time) ([]domain.Event, error) {
	mindset, ok := state.(NPCMindsetLifecycle)
	if !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	_, changed, err := mindset.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCMindsetRetiredEvent{EventMeta: domain.NewEventMeta(now), NPCMindsetID: mindset.ID, RetiredByOperatorID: cmd.RetiredByOperatorID}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものは NPC のアバターから使われうるため）。削除はすべての面を終えるので、2 つの重み・ライフサイクルの状態・
// 名簿（消す思考パターンの持ち主のタグで読んだもの。名前も手放す）の 4 つを受け取る
func DecideNPCMindsetDelete(
	actionWeights, criterionWeights, lifecycle NPCMindsetState, name NPCMindsetNameState, cmd NPCMindsetDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	mindset, ok := actionWeights.(NPCMindsetActionWeights)
	if !ok || !name.Registered {
		return nil, ErrInvalidNPCMindsetState
	}
	if _, ok := criterionWeights.(NPCMindsetCriterionWeights); !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	status, ok := lifecycle.(NPCMindsetLifecycle)
	if !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	if status.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &NPCMindsetDeletedEvent{EventMeta: domain.NewEventMeta(now), NPCMindsetID: mindset.ID, Name: name.Current, DeletedByOperatorID: cmd.DeletedByOperatorID}
	return []domain.Event{event}, nil
}
