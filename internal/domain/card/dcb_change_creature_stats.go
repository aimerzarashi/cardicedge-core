package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func ChangeCreatureStatsBoundary(cardID ID) domain.Boundary[ChangeCreatureStatsState] {
	return specBoundary(cardID, EvolveChangeCreatureStats)
}

// 画面で攻撃力と体力を並べて直すため、1 つの操作にまとめる
type ChangeCreatureStatsCommand struct {
	CardID              ID
	Attack              Attack
	HitPoints           HitPoints
	ChangedByOperatorID operator.ID
}

type ChangeCreatureStatsState struct {
	Creature  bool
	Attack    Attack
	HitPoints HitPoints
}

func EvolveChangeCreatureStats(
	cardID ID, events []domain.RecordedEvent,
) (ChangeCreatureStatsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return ChangeCreatureStatsState{Creature: creature, Attack: spec.Attack, HitPoints: spec.HitPoints}, err
}

func DecideChangeCreatureStats(
	state ChangeCreatureStatsState, cmd ChangeCreatureStatsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Attack == cmd.Attack && state.HitPoints == cmd.HitPoints {
		return nil, nil
	}
	event := &CreatureStatsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Attack:              cmd.Attack,
		HitPoints:           cmd.HitPoints,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
