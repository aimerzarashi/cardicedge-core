package gamerule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 登録のイベントは既定の spec を明示して持つ（既定の値を後で変えても、登録したルールの値が変わらないため）
func DecideGameRuleRegister(state GameRuleState, cmd GameRuleRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredGameRule)
	if !ok {
		return nil, ErrInvalidGameRuleState
	}
	event := &GameRuleRegisteredEvent{
		EventMeta: domain.NewEventMeta(now), GameRuleID: s.ID, PublicID: cmd.PublicID, PlayerSpec: DefaultPlayerSpec(), MatchSpec: DefaultMatchSpec(),
	}
	return []domain.Event{event}, nil
}

// 同じ値ならイベントを作らない（画面の revision を古くしないため）
func DecideGameRuleChangePlayerSpec(state GameRuleState, cmd GameRuleChangePlayerSpecCommand, now time.Time) ([]domain.Event, error) {
	rule, ok := state.(GameRulePlayerSpec)
	if !ok {
		return nil, ErrInvalidGameRuleState
	}
	if rule.Spec == cmd.Spec {
		return nil, nil
	}
	event := &GameRulePlayerSpecChangedEvent{EventMeta: domain.NewEventMeta(now), GameRuleID: rule.ID, PlayerSpec: cmd.Spec, ChangedByOperatorID: cmd.ChangedByOperatorID}
	return []domain.Event{event}, nil
}

// 項目をまたぐ決まりは、コマンドの spec を作るとき（NewMatchSpec）に確かめ済み
func DecideGameRuleChangeMatchSpec(state GameRuleState, cmd GameRuleChangeMatchSpecCommand, now time.Time) ([]domain.Event, error) {
	rule, ok := state.(GameRuleMatchSpec)
	if !ok {
		return nil, ErrInvalidGameRuleState
	}
	if rule.Spec.Equal(cmd.Spec) {
		return nil, nil
	}
	event := &GameRuleMatchSpecChangedEvent{EventMeta: domain.NewEventMeta(now), GameRuleID: rule.ID, MatchSpec: cmd.Spec, ChangedByOperatorID: cmd.ChangedByOperatorID}
	return []domain.Event{event}, nil
}
