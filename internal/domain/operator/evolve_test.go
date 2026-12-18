package operator_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func TestEvolveAccount_ReturnsLinkedOperator(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	registered := register(t, id, address)
	history := append(registered, link(t, acc, address, registered...)...)
	var accountEvents []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if _, ok := recorded.Event.(*operator.AccountLinkedEvent); ok {
			accountEvents = append(accountEvents, recorded)
		}
	}

	state, err := operator.EvolveAccount(acc, accountEvents)

	require.NoError(t, err)
	require.True(t, state.Linked)
	require.Equal(t, id, state.Operator)
}
