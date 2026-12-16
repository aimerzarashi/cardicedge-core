package studiorule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 登録は、ルールの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// ルールのイベントは既定の spec を明示して持つ（既定の値を後で変えても、登録したルールの値が変わらないため）
func DecideStudioRuleRegister(
	state StudioRuleRegisterState, cmd StudioRuleRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidStudioRuleState
	}
	if state.NameUsed {
		return nil, ErrStudioRuleNameAlreadyRegistered
	}
	return []domain.Event{
		&StudioRuleRegisteredEvent{
			EventMeta:    domain.NewEventMeta(now),
			StudioRuleID: cmd.StudioRuleID,
			PublicID:     cmd.PublicID,
			BoardSpec:    DefaultBoardSpec(),
		},
		&StudioRuleNameRegisteredEvent{
			EventMeta:    domain.NewEventMeta(now),
			Name:         cmd.Name,
			StudioRuleID: cmd.StudioRuleID,
		},
	}, nil
}

// 同じ値ならイベントを作らない（画面の revision を古くしないため）
func DecideStudioRuleChangeBoardSpec(
	state StudioRuleChangeBoardSpecState, cmd StudioRuleChangeBoardSpecCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Spec == cmd.Spec {
		return nil, nil
	}
	event := &StudioRuleBoardSpecChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		StudioRuleID:        cmd.StudioRuleID,
		BoardSpec:           cmd.Spec,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
