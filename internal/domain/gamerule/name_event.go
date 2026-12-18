package gamerule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前の名簿に、この名前をこのルールが使うと載せた事実
type GameRuleNameRegisteredEvent struct {
	domain.EventMeta
	Name       Name
	GameRuleID ID
}

var gameRuleNameRegisteredEventName = domain.NewEventName("GameRuleNameRegisteredEvent")

func (*GameRuleNameRegisteredEvent) isGameRuleEvent() {}

// ルールのタグを付けないのは、ルールの判断が名前を使わず、名簿の操作とルールの操作を衝突させないため
func (e *GameRuleNameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{GameRuleNameTag(e.Name)}
}

func (*GameRuleNameRegisteredEvent) EventType() domain.EventName {
	return gameRuleNameRegisteredEventName
}

func (*GameRuleNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeGameRuleNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GameRuleNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
