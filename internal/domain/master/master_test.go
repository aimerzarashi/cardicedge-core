package master_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

func TestNewAvailability_ReadsOnlyKnownValues(t *testing.T) {
	for _, want := range []master.Availability{master.AvailabilityAvailable, master.AvailabilityUnavailable} {
		availability, err := master.NewAvailability(want.String())

		require.NoError(t, err)
		require.Equal(t, want, availability)
	}

	_, err := master.NewAvailability("retired")

	require.ErrorIs(t, err, master.ErrAvailabilityUnknown)
}
