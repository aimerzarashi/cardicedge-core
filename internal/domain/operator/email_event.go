package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// メールアドレスの名簿に、このアドレスをこのオペレーターが使うと載せた事実
type OperatorEmailRegisteredEvent struct {
	domain.EventMeta
	Email      Email
	OperatorID ID
}

var operatorEmailRegisteredEventName = domain.NewEventName("OperatorEmailRegisteredEvent")

func (*OperatorEmailRegisteredEvent) isOperatorEvent() {}

// オペレーターのタグを付けないのは、オペレーターの判断がアドレスを使わず、名簿の操作とオペレーターの操作を衝突させないため
func (e *OperatorEmailRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{OperatorEmailTag(e.Email)}
}

func (*OperatorEmailRegisteredEvent) EventType() domain.EventName {
	return operatorEmailRegisteredEventName
}

func (*OperatorEmailRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeOperatorEmailRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &OperatorEmailRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
