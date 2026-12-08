package studiorules

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

type StudioRulesEvent interface {
	domain.Event
	isStudioRulesEvent()
}

// ルール自身の値だけを持つ。名前は名簿の事実（StudioRulesNameRegisteredEvent）なので持たない。
// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）
type StudioRulesRegisteredEvent struct {
	domain.EventMeta
	StudioRulesID ID
	PublicID      uuid.UUID
	Rules         Rules
}

var studioRulesRegisteredEventName = domain.NewEventName("StudioRulesRegisteredEvent")

func (*StudioRulesRegisteredEvent) isStudioRulesEvent() {}

func (e *StudioRulesRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{StudioRulesTag(e.StudioRulesID)}
}

func (*StudioRulesRegisteredEvent) EventType() domain.EventName {
	return studioRulesRegisteredEventName
}

func (*StudioRulesRegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeStudioRulesRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &StudioRulesRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
