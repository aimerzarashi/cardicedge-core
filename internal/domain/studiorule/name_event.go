package studiorule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前の名簿に、この名前をこのルールが使うと載せた事実
type StudioRuleNameRegisteredEvent struct {
	domain.EventMeta
	Name         Name
	StudioRuleID ID
}

var studioRuleNameRegisteredEventName = domain.NewEventName("StudioRuleNameRegisteredEvent")

func (*StudioRuleNameRegisteredEvent) isStudioRuleEvent() {}

// ルールのタグを付けないのは、ルールの判断が名前を使わず、名簿の操作とルールの操作を衝突させないため
func (e *StudioRuleNameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{StudioRuleNameTag(e.Name)}
}

func (*StudioRuleNameRegisteredEvent) EventType() domain.EventName {
	return studioRuleNameRegisteredEventName
}

func (*StudioRuleNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeStudioRuleNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StudioRuleNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
