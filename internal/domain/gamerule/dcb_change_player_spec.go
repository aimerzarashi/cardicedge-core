package gamerule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 変えた後のプレイヤーの spec の全体
type ChangePlayerSpecCommand struct {
	GameRuleID          ID
	Spec                PlayerSpec
	ChangedByOperatorID operator.ID
}

// spec ごとにタグを分ける（2 つの spec の変更は互いに衝突せず、互いの revision を古くしない）
func (c ChangePlayerSpecCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.GameRuleID), PlayerSpecTag(c.GameRuleID)}
}

func (c ChangePlayerSpecCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangePlayerSpecState struct {
	Lifecycle Lifecycle
	Spec      PlayerSpec
}

func (c ChangePlayerSpecCommand) Evolve(events []domain.RecordedEvent) (ChangePlayerSpecState, error) {
	lifecycle, err := EvolveLifecycle(c.GameRuleID, events)
	if err != nil {
		return ChangePlayerSpecState{}, err
	}
	spec, specErr := evolvePlayerSpec(c.GameRuleID, events)
	return ChangePlayerSpecState{Lifecycle: lifecycle, Spec: spec}, specErr
}

// 同じ値ならイベントを作らない（画面の revision を古くしないため）
func (c ChangePlayerSpecCommand) Decide(state ChangePlayerSpecState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrGameRuleNotFound
	}
	if state.Spec == c.Spec {
		return nil, nil
	}
	event := &PlayerSpecChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GameRuleID:          c.GameRuleID,
		PlayerSpec:          c.Spec,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
