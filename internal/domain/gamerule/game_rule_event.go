package gamerule

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type GameRuleEvent interface {
	domain.Event
	isGameRuleEvent()
}

// ルール自身の値だけを持つ。名前は名簿の事実（GameRuleNameRegisteredEvent）なので持たない。
// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// spec は既定の値を明示して持つので、2 つの spec のタグも付ける（spec の境界の始まり）
type GameRuleRegisteredEvent struct {
	domain.EventMeta
	GameRuleID ID
	PublicID   uuid.UUID
	PlayerSpec PlayerSpec
	MatchSpec  MatchSpec
}

var gameRuleRegisteredEventName = domain.NewEventName("GameRuleRegisteredEvent")

func (*GameRuleRegisteredEvent) isGameRuleEvent() {}

func (e *GameRuleRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		GameRuleLifecycleTag(e.GameRuleID), GameRulePlayerSpecTag(e.GameRuleID), GameRuleMatchSpecTag(e.GameRuleID),
	}
}

func (*GameRuleRegisteredEvent) EventType() domain.EventName {
	return gameRuleRegisteredEventName
}

func (*GameRuleRegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeGameRuleRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GameRuleRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後のプレイヤーの spec の全体を持つ
type GameRulePlayerSpecChangedEvent struct {
	domain.EventMeta
	GameRuleID          ID
	PlayerSpec          PlayerSpec
	ChangedByOperatorID operator.ID
}

var gameRulePlayerSpecChangedEventName = domain.NewEventName("GameRulePlayerSpecChangedEvent")

func (*GameRulePlayerSpecChangedEvent) isGameRuleEvent() {}

func (e *GameRulePlayerSpecChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{GameRulePlayerSpecTag(e.GameRuleID)}
}

func (*GameRulePlayerSpecChangedEvent) EventType() domain.EventName {
	return gameRulePlayerSpecChangedEventName
}

func (*GameRulePlayerSpecChangedEvent) SchemaVersion() int {
	return 1
}

func decodeGameRulePlayerSpecChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GameRulePlayerSpecChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の対戦の spec の全体を持つ
type GameRuleMatchSpecChangedEvent struct {
	domain.EventMeta
	GameRuleID          ID
	MatchSpec           MatchSpec
	ChangedByOperatorID operator.ID
}

var gameRuleMatchSpecChangedEventName = domain.NewEventName("GameRuleMatchSpecChangedEvent")

func (*GameRuleMatchSpecChangedEvent) isGameRuleEvent() {}

func (e *GameRuleMatchSpecChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{GameRuleMatchSpecTag(e.GameRuleID)}
}

func (*GameRuleMatchSpecChangedEvent) EventType() domain.EventName {
	return gameRuleMatchSpecChangedEventName
}

func (*GameRuleMatchSpecChangedEvent) SchemaVersion() int {
	return 1
}

func decodeGameRuleMatchSpecChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &GameRuleMatchSpecChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
