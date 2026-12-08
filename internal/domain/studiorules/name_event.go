package studiorules

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名前の名簿に、この名前をこのルールが使うと載せた事実
type StudioRulesNameRegisteredEvent struct {
	domain.EventMeta
	Name          Name
	StudioRulesID ID
}

var studioRulesNameRegisteredEventName = domain.NewEventName("StudioRulesNameRegisteredEvent")

func (*StudioRulesNameRegisteredEvent) isStudioRulesEvent() {}

// ルールのタグを付けないのは、ルールの判断が名前を使わず、名簿の操作とルールの操作を衝突させないため
func (e *StudioRulesNameRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{StudioRulesNameTag(e.Name)}
}

func (*StudioRulesNameRegisteredEvent) EventType() domain.EventName {
	return studioRulesNameRegisteredEventName
}

func (*StudioRulesNameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeStudioRulesNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StudioRulesNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
