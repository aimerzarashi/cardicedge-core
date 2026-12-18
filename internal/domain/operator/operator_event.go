package operator

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

type OperatorEvent interface {
	domain.Event
	isOperatorEvent()
}

// オペレーター自身の属性だけを持つ。メールアドレスは名簿の事実（OperatorEmailRegisteredEvent）なので持たない。
// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）
type OperatorRegisteredEvent struct {
	domain.EventMeta
	OperatorID ID
	PublicID   uuid.UUID
}

var operatorRegisteredEventName = domain.NewEventName("OperatorRegisteredEvent")

func (*OperatorRegisteredEvent) isOperatorEvent() {}

func (e *OperatorRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{OperatorLifecycleTag(e.OperatorID)}
}

func (*OperatorRegisteredEvent) EventType() domain.EventName {
	return operatorRegisteredEventName
}

func (*OperatorRegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeOperatorRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &OperatorRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
