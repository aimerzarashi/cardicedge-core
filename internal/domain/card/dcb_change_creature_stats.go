package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 画面で攻撃力と体力を並べて直すため、1 つの操作にまとめる
type ChangeCreatureStatsCommand struct {
	CardID              ID
	Attack              Attack
	HitPoints           HitPoints
	ChangedByOperatorID operator.ID
}

func (c ChangeCreatureStatsCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.CardID), SpecTag(c.CardID)}
}

func (c ChangeCreatureStatsCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeCreatureStatsState struct {
	Lifecycle Lifecycle
	Creature  bool
	Attack    Attack
	HitPoints HitPoints
}

func (c ChangeCreatureStatsCommand) Evolve(events []domain.RecordedEvent) (ChangeCreatureStatsState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return ChangeCreatureStatsState{}, err
	}
	spec, creature, specErr := evolveCreature(c.CardID, events)
	return ChangeCreatureStatsState{
		Lifecycle: lifecycle,
		Creature:  creature,
		Attack:    spec.Attack,
		HitPoints: spec.HitPoints,
	}, specErr
}

func (c ChangeCreatureStatsCommand) Decide(state ChangeCreatureStatsState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Registered); !ok {
		return nil, ErrCardNotFound
	}
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Attack == c.Attack && state.HitPoints == c.HitPoints {
		return nil, nil
	}
	event := &CreatureStatsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              c.CardID,
		Attack:              c.Attack,
		HitPoints:           c.HitPoints,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
