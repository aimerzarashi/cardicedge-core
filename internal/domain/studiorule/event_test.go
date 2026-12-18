package studiorule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

func TestEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	events := then(history, f.changeBoardSpec(t, f.boardSpecCommand(t, 4, 16), history...))
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range studiorule.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}

	require.Len(t, events, len(decoders))
	for _, event := range events {
		t.Run(event.EventType().String(), func(t *testing.T) {
			payload, marshalErr := domain.MarshalPayload(event)
			require.NoError(t, marshalErr)

			restored, decodeErr := decoders[event.EventType()](event.GetMeta(), event.SchemaVersion(), payload)

			require.NoError(t, decodeErr)
			require.Equal(t, event, restored)
		})
	}
}
