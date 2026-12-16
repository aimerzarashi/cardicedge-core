package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func CardChangeCreatureStatsBoundary(cardID ID) domain.Boundary[CardChangeCreatureStatsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureStats)
}

// 画面で攻撃力と体力を並べて直すため、1 つの操作にまとめる
type CardChangeCreatureStatsCommand struct {
	CardID              ID
	Attack              Attack
	HitPoints           HitPoints
	ChangedByOperatorID operator.ID
}

type CardChangeCreatureStatsState struct {
	Creature  bool
	Attack    Attack
	HitPoints HitPoints
}

func EvolveCardChangeCreatureStats(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureStatsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureStatsState{Creature: creature, Attack: spec.Attack, HitPoints: spec.HitPoints}, err
}

func DecideCardChangeCreatureStats(
	state CardChangeCreatureStatsState, cmd CardChangeCreatureStatsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Attack == cmd.Attack && state.HitPoints == cmd.HitPoints {
		return nil, nil
	}
	event := &CardCreatureStatsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Attack:              cmd.Attack,
		HitPoints:           cmd.HitPoints,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
