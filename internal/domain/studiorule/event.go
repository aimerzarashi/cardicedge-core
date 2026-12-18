package studiorule

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName       = domain.NewEventName("StudioRuleRegisteredEvent")
	boardSpecChangedEventName = domain.NewEventName("StudioRuleBoardSpecChangedEvent")
	nameRegisteredEventName   = domain.NewEventName("StudioRuleNameRegisteredEvent")
)

type Event interface {
	domain.Event
	isStudioRuleEvent()
}

// ルール自身の値だけを持つ。名前は名簿の事実（StudioRuleNameRegisteredEvent）なので持たない。
// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// spec は既定の値を明示して持つので、spec のタグも付ける（spec の境界の始まり）
type RegisteredEvent struct {
	domain.EventMeta
	StudioRuleID ID
	PublicID     uuid.UUID
	BoardSpec    BoardSpec
}

func (*RegisteredEvent) isStudioRuleEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.StudioRuleID), BoardSpecTag(e.StudioRuleID)}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeStudioRuleRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後のボードの spec の全体を持つ
type BoardSpecChangedEvent struct {
	domain.EventMeta
	StudioRuleID        ID
	BoardSpec           BoardSpec
	ChangedByOperatorID operator.ID
}

func (*BoardSpecChangedEvent) isStudioRuleEvent() {}

func (e *BoardSpecChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardSpecTag(e.StudioRuleID)}
}

func (*BoardSpecChangedEvent) EventType() domain.EventName {
	return boardSpecChangedEventName
}

func (*BoardSpecChangedEvent) SchemaVersion() int {
	return 1
}

func decodeStudioRuleBoardSpecChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardSpecChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこのルールが使うと載せた事実
type NameRegisteredEvent struct {
	domain.EventMeta
	Name         Name
	StudioRuleID ID
}

func (*NameRegisteredEvent) isStudioRuleEvent() {}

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

func decodeStudioRuleNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
