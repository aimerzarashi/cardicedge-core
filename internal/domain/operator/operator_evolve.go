package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func EvolveOperatorRegister(operatorID ID, email Email, events []domain.RecordedEvent) (OperatorRegisterState, error) {
	tag := OperatorLifecycleTag(operatorID)
	var state OperatorRegisterState
	for _, recorded := range events {
		if !hasTag(recorded, tag) {
			continue
		}
		if _, ok := recorded.Event.(*OperatorRegisteredEvent); !ok || state.Registered {
			return OperatorRegisterState{}, ErrInvalidOperatorState
		}
		state.Registered = true
	}
	roster, err := evolveEmailRoster(email, events)
	if err != nil {
		return OperatorRegisterState{}, err
	}
	state.EmailUsed = roster.registered
	return state, nil
}
