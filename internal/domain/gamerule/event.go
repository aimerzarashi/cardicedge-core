package gamerule

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName        = domain.NewEventName("GameRuleRegisteredEvent")
	playerSpecChangedEventName = domain.NewEventName("GameRulePlayerSpecChangedEvent")
	matchSpecChangedEventName  = domain.NewEventName("GameRuleMatchSpecChangedEvent")
	nameRegisteredEventName    = domain.NewEventName("GameRuleNameRegisteredEvent")
)

type Event interface {
	domain.Event
	isGameRuleEvent()
}

// ルール自身の値だけを持つ。名前は名簿の事実（GameRuleNameRegisteredEvent）なので持たない。
// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// spec は既定の値を明示して持つので、2 つの spec のタグも付ける（spec の境界の始まり）
type RegisteredEvent struct {
	domain.EventMeta
	GameRuleID ID
	PublicID   uuid.UUID
	PlayerSpec PlayerSpec
	MatchSpec  MatchSpec
}

func (*RegisteredEvent) isGameRuleEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.GameRuleID), PlayerSpecTag(e.GameRuleID), MatchSpecTag(e.GameRuleID),
	}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeGameRuleRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後のプレイヤーの spec の全体を持つ
type PlayerSpecChangedEvent struct {
	domain.EventMeta
	GameRuleID          ID
	PlayerSpec          PlayerSpec
	ChangedByOperatorID operator.ID
}

func (*PlayerSpecChangedEvent) isGameRuleEvent() {}

func (e *PlayerSpecChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PlayerSpecTag(e.GameRuleID)}
}

func (*PlayerSpecChangedEvent) EventType() domain.EventName {
	return playerSpecChangedEventName
}

func (*PlayerSpecChangedEvent) SchemaVersion() int {
	return 1
}

func decodeGameRulePlayerSpecChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PlayerSpecChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の対戦の spec の全体を持つ
type MatchSpecChangedEvent struct {
	domain.EventMeta
	GameRuleID          ID
	MatchSpec           MatchSpec
	ChangedByOperatorID operator.ID
}

func (*MatchSpecChangedEvent) isGameRuleEvent() {}

func (e *MatchSpecChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{MatchSpecTag(e.GameRuleID)}
}

func (*MatchSpecChangedEvent) EventType() domain.EventName {
	return matchSpecChangedEventName
}

func (*MatchSpecChangedEvent) SchemaVersion() int {
	return 1
}

func decodeGameRuleMatchSpecChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &MatchSpecChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこのルールが使うと載せた事実
type NameRegisteredEvent struct {
	domain.EventMeta
	Name       Name
	GameRuleID ID
}

func (*NameRegisteredEvent) isGameRuleEvent() {}

// ルールのタグを付けないのは、ルールの判断が名前を使わず、名簿の操作とルールの操作を衝突させないため
func (e *NameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NameTag(e.Name)}
}

func (*NameRegisteredEvent) EventType() domain.EventName {
	return nameRegisteredEventName
}

func (*NameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeGameRuleNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
