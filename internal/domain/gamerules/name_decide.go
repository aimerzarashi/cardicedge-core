package gamerules

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// cmd.Name のタグを読んでいなければ、保存のときに Save が ErrUnreadTag を返す（読み忘れで「使われていない」と見えても書けない）
func DecideGameRulesNameRegister(state GameRulesNameState, cmd GameRulesNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if _, used := state.Users[domain.NormalizeName(cmd.Name.String())]; used {
		return nil, ErrGameRulesNameAlreadyRegistered
	}
	event := &GameRulesNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, GameRulesID: cmd.GameRulesID}
	return []domain.Event{event}, nil
}
