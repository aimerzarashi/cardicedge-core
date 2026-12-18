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
)

// ルールのイベントは、変える面のタグを付ける（登録はすべての面と名簿のタグ、spec の変更はそれぞれの spec）
type Event interface {
	domain.Event
	isGameRuleEvent()
}

// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// spec は既定の値を明示して持つので、2 つの spec のタグも付ける（spec の境界の始まり）。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230）。名簿のタグは名前のタグだけで、持ち主のタグは持たない
// （名前を変える操作が無く、名前から持ち主はこのイベントで引けるため）
type RegisteredEvent struct {
	domain.EventMeta
	GameRuleID ID
	PublicID   uuid.UUID
	Name       Name
	PlayerSpec PlayerSpec
	MatchSpec  MatchSpec
}

func (*RegisteredEvent) isGameRuleEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.GameRuleID),
		PlayerSpecTag(e.GameRuleID),
		MatchSpecTag(e.GameRuleID),
		NameTag(e.Name),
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
