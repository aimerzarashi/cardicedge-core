package gamerules

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// ルールの値の決まりは Rules を作るとき（New）に確かめ済みなので、ここでは状態だけを見る
func DecideGameRulesRegister(state GameRulesState, cmd GameRulesRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredGameRules)
	if !ok {
		return nil, ErrInvalidGameRulesState
	}
	event := &GameRulesRegisteredEvent{EventMeta: domain.NewEventMeta(now), GameRulesID: s.ID, PublicID: cmd.PublicID, Rules: cmd.Rules}
	return []domain.Event{event}, nil
}
