package gamerule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 変えた後の対戦の spec の全体（NewMatchSpec で確かめたもの）
type ChangeMatchSpecCommand struct {
	GameRuleID          ID
	Spec                MatchSpec
	ChangedByOperatorID operator.ID
}

func (c ChangeMatchSpecCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.GameRuleID), MatchSpecTag(c.GameRuleID)}
}

func (c ChangeMatchSpecCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeMatchSpecState struct {
	Lifecycle Lifecycle
	Spec      MatchSpec
}

func (c ChangeMatchSpecCommand) Evolve(events []domain.RecordedEvent) (ChangeMatchSpecState, error) {
	lifecycle, err := EvolveLifecycle(c.GameRuleID, events)
	if err != nil {
		return ChangeMatchSpecState{}, err
	}
	spec, specErr := EvolveMatchSpec(c.GameRuleID, events)
	return ChangeMatchSpecState{Lifecycle: lifecycle, Spec: spec}, specErr
}

// 項目をまたぐ決まりは、コマンドの spec を作るとき（NewMatchSpec）に確かめ済み
func (c ChangeMatchSpecCommand) Decide(state ChangeMatchSpecState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrGameRuleNotFound
	}
	if state.Spec.Equal(c.Spec) {
		return nil, nil
	}
	event := &MatchSpecChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GameRuleID:          c.GameRuleID,
		MatchSpec:           c.Spec,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
