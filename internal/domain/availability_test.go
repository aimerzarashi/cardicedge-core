package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func TestNewAvailability_ReadsOnlyKnownValues(t *testing.T) {
	for _, want := range []domain.Availability{domain.AvailabilityAvailable, domain.AvailabilityUnavailable} {
		availability, err := domain.NewAvailability(want.String())

		require.NoError(t, err)
		require.Equal(t, want, availability)
	}

	_, err := domain.NewAvailability("retired")

	require.ErrorIs(t, err, domain.ErrAvailabilityUnknown)
}
