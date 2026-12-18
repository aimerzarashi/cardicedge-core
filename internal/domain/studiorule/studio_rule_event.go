package studiorule

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type StudioRuleEvent interface {
	domain.Event
	isStudioRuleEvent()
}

// ルール自身の値だけを持つ。名前は名簿の事実（StudioRuleNameRegisteredEvent）なので持たない。
// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// spec は既定の値を明示して持つので、spec のタグも付ける（spec の境界の始まり）
type StudioRuleRegisteredEvent struct {
	domain.EventMeta
	StudioRuleID ID
	PublicID     uuid.UUID
	BoardSpec    BoardSpec
}

var studioRuleRegisteredEventName = domain.NewEventName("StudioRuleRegisteredEvent")

func (*StudioRuleRegisteredEvent) isStudioRuleEvent() {}

func (e *StudioRuleRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StudioRuleLifecycleTag(e.StudioRuleID), StudioRuleBoardSpecTag(e.StudioRuleID)}
}

func (*StudioRuleRegisteredEvent) EventType() domain.EventName {
	return studioRuleRegisteredEventName
}

func (*StudioRuleRegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeStudioRuleRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StudioRuleRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後のボードの spec の全体を持つ
type StudioRuleBoardSpecChangedEvent struct {
	domain.EventMeta
	StudioRuleID        ID
	BoardSpec           BoardSpec
	ChangedByOperatorID operator.ID
}

var studioRuleBoardSpecChangedEventName = domain.NewEventName("StudioRuleBoardSpecChangedEvent")

func (*StudioRuleBoardSpecChangedEvent) isStudioRuleEvent() {}

func (e *StudioRuleBoardSpecChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StudioRuleBoardSpecTag(e.StudioRuleID)}
}

func (*StudioRuleBoardSpecChangedEvent) EventType() domain.EventName {
	return studioRuleBoardSpecChangedEventName
}

func (*StudioRuleBoardSpecChangedEvent) SchemaVersion() int {
	return 1
}

func decodeStudioRuleBoardSpecChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StudioRuleBoardSpecChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
