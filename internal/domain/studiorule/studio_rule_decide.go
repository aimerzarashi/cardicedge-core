package studiorule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 登録のイベントは既定の spec を明示して持つ（既定の値を後で変えても、登録したルールの値が変わらないため）
func DecideStudioRuleRegister(state StudioRuleState, cmd StudioRuleRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredStudioRule)
	if !ok {
		return nil, ErrInvalidStudioRuleState
	}
	event := &StudioRuleRegisteredEvent{EventMeta: domain.NewEventMeta(now), StudioRuleID: s.ID, PublicID: cmd.PublicID, BoardSpec: DefaultBoardSpec()}
	return []domain.Event{event}, nil
}

// 同じ値ならイベントを作らない（画面の revision を古くしないため）
func DecideStudioRuleChangeBoardSpec(state StudioRuleState, cmd StudioRuleChangeBoardSpecCommand, now time.Time) ([]domain.Event, error) {
	rule, ok := state.(StudioRuleBoardSpec)
	if !ok {
		return nil, ErrInvalidStudioRuleState
	}
	if rule.Spec == cmd.Spec {
		return nil, nil
	}
	event := &StudioRuleBoardSpecChangedEvent{EventMeta: domain.NewEventMeta(now), StudioRuleID: rule.ID, BoardSpec: cmd.Spec, ChangedByOperatorID: cmd.ChangedByOperatorID}
	return []domain.Event{event}, nil
}
