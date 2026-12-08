package gamerules

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

type GameRulesEvent interface {
	domain.Event
	isGameRulesEvent()
}

// ルール自身の値だけを持つ。名前は名簿の事実（GameRulesNameRegisteredEvent）なので持たない。
// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）
type GameRulesRegisteredEvent struct {
	domain.EventMeta
	GameRulesID ID
	PublicID    uuid.UUID
	Rules       Rules
}

var gameRulesRegisteredEventName = domain.NewEventName("GameRulesRegisteredEvent")

func (*GameRulesRegisteredEvent) isGameRulesEvent() {}

func (e *GameRulesRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{GameRulesTag(e.GameRulesID)}
}

func (*GameRulesRegisteredEvent) EventType() domain.EventName {
	return gameRulesRegisteredEventName
}

func (*GameRulesRegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeGameRulesRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GameRulesRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
