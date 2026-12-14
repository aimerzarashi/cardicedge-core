package gamerule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 登録は、ルールの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// ルールのイベントは既定の spec を明示して持つ（既定の値を後で変えても、登録したルールの値が変わらないため）
func DecideGameRuleRegister(
	state GameRuleRegisterState, cmd GameRuleRegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidGameRuleState
	}
	if state.NameUsed {
		return nil, ErrGameRuleNameAlreadyRegistered
	}
	return []domain.Event{
		&GameRuleRegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			GameRuleID: cmd.GameRuleID,
			PublicID:   cmd.PublicID,
			PlayerSpec: DefaultPlayerSpec(),
			MatchSpec:  DefaultMatchSpec(),
		},
		&GameRuleNameRegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			Name:       cmd.Name,
			GameRuleID: cmd.GameRuleID,
		},
	}, nil
}

// 同じ値ならイベントを作らない（画面の revision を古くしないため）
func DecideGameRuleChangePlayerSpec(
	state GameRuleChangePlayerSpecState, cmd GameRuleChangePlayerSpecCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Spec == cmd.Spec {
		return nil, nil
	}
	event := &GameRulePlayerSpecChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GameRuleID:          cmd.GameRuleID,
		PlayerSpec:          cmd.Spec,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 項目をまたぐ決まりは、コマンドの spec を作るとき（NewMatchSpec）に確かめ済み
func DecideGameRuleChangeMatchSpec(
	state GameRuleChangeMatchSpecState, cmd GameRuleChangeMatchSpecCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Spec.Equal(cmd.Spec) {
		return nil, nil
	}
	event := &GameRuleMatchSpecChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GameRuleID:          cmd.GameRuleID,
		MatchSpec:           cmd.Spec,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
