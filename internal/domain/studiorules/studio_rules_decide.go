package studiorules

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// ルールの値の決まりは Rules の部品を作るとき（board.NewSizeRange）に確かめ済みなので、ここでは状態だけを見る
func DecideStudioRulesRegister(state StudioRulesState, cmd StudioRulesRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredStudioRules)
	if !ok {
		return nil, ErrInvalidStudioRulesState
	}
	event := &StudioRulesRegisteredEvent{EventMeta: domain.NewEventMeta(now), StudioRulesID: s.ID, PublicID: cmd.PublicID, Rules: cmd.Rules}
	return []domain.Event{event}, nil
}
