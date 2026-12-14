package npcmindset

import (
	"maps"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 変えても同じになる操作（同じ重み・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

// 登録は、思考パターンの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）
func DecideNPCMindsetRegister(
	state NPCMindsetRegisterState, cmd NPCMindsetRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidNPCMindsetState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&NPCMindsetRegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCMindsetID:           cmd.NPCMindsetID,
			PublicID:               cmd.PublicID,
			ActionWeights:          DefaultActionWeights(),
			CriterionWeights:       DefaultCriterionWeights(),
			RegisteredByOperatorID: cmd.RegisteredByOperatorID,
		},
		&NPCMindsetNameRegisteredEvent{
			EventMeta:    domain.NewEventMeta(now),
			Name:         cmd.Name,
			NPCMindsetID: cmd.NPCMindsetID,
		},
	}, nil
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。公開中の重みを変えても、
// 始めた対戦は始めるときに写した重みで進む。2026-12-12 オーナー。core#226）
func DecideNPCMindsetSetActionWeights(
	state NPCMindsetSetActionWeightsState, cmd NPCMindsetSetActionWeightsCommand, now time.Time,
) ([]domain.Event, error) {
	if !cmd.ActionWeights.complete() {
		return nil, ErrActionWeightsMismatch
	}
	if maps.Equal(state.ActionWeights, cmd.ActionWeights) {
		return nil, nil
	}
	event := &NPCMindsetActionWeightsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCMindsetID:        cmd.NPCMindsetID,
		ActionWeights:       maps.Clone(cmd.ActionWeights),
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 状態を見ない理由は DecideNPCMindsetSetActionWeights と同じ
func DecideNPCMindsetSetCriterionWeights(
	state NPCMindsetSetCriterionWeightsState, cmd NPCMindsetSetCriterionWeightsCommand, now time.Time,
) ([]domain.Event, error) {
	if !cmd.CriterionWeights.complete() {
		return nil, ErrCriterionWeightsMismatch
	}
	if maps.Equal(state.CriterionWeights, cmd.CriterionWeights) {
		return nil, nil
	}
	event := &NPCMindsetCriterionWeightsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCMindsetID:        cmd.NPCMindsetID,
		CriterionWeights:    maps.Clone(cmd.CriterionWeights),
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 公開に満たす条件は無い（重みはどの値でも NPC が選べる）
func DecideNPCMindsetPublish(
	state NPCMindsetPublishState, cmd NPCMindsetPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCMindsetPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		NPCMindsetID:          cmd.NPCMindsetID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideNPCMindsetRetire(
	state NPCMindsetRetireState, cmd NPCMindsetRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &NPCMindsetRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCMindsetID:        cmd.NPCMindsetID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものは NPC のアバターから使われうるため）。名前も手放す
func DecideNPCMindsetDelete(
	state NPCMindsetDeleteState, cmd NPCMindsetDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &NPCMindsetDeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		NPCMindsetID:        cmd.NPCMindsetID,
		Name:                state.Name,
		DeletedByOperatorID: cmd.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
