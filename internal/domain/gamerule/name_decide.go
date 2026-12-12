package gamerule

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// cmd.Name のタグを読んでいなければ、保存のときに Save が ErrUnreadTag を返す（読み忘れで「使われていない」と見えても書けない）
func DecideGameRuleNameRegister(state GameRuleNameState, cmd GameRuleNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if _, used := state.Users[domain.NormalizeName(cmd.Name.String())]; used {
		return nil, ErrGameRuleNameAlreadyRegistered
	}
	event := &GameRuleNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, GameRuleID: cmd.GameRuleID}
	return []domain.Event{event}, nil
}
