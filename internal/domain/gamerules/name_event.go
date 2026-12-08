package gamerules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前の名簿に、この名前をこのルールが使うと載せた事実
type GameRulesNameRegisteredEvent struct {
	domain.EventMeta
	Name        Name
	GameRulesID ID
}

var gameRulesNameRegisteredEventName = domain.NewEventName("GameRulesNameRegisteredEvent")

func (*GameRulesNameRegisteredEvent) isGameRulesEvent() {}

// ルールのタグを付けないのは、ルールの判断が名前を使わず、名簿の操作とルールの操作を衝突させないため
func (e *GameRulesNameRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{GameRulesNameTag(e.Name)}
}

func (*GameRulesNameRegisteredEvent) EventType() domain.EventName {
	return gameRulesNameRegisteredEventName
}

func (*GameRulesNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeGameRulesNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GameRulesNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
