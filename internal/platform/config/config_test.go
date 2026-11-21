package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/config"
)

func setRequired(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"STUDIO_DB_DSN", "GAME_DB_DSN", "STUDIO_JWKS_URL", "STUDIO_JWT_ISSUER", "STUDIO_JWT_AUDIENCE",
		"GAME_JWKS_URL", "GAME_JWT_ISSUER", "GAME_JWT_AUDIENCE", "STUDIO_INITIAL_OPERATOR_EMAIL",
	} {
		t.Setenv(name, "x")
	}
}

func TestLoad_ReadsEventPollIntervalInMilliseconds(t *testing.T) {
	setRequired(t)
	t.Setenv("EVENT_POLL_INTERVAL_MS", "500")

	cfg, err := config.Load()

	require.NoError(t, err)
	require.Equal(t, 500*time.Millisecond, cfg.EventPollInterval)
}

func TestLoad_RejectsInvalidEventPollInterval(t *testing.T) {
	tests := map[string]string{
		"missing":  "",
		"zero":     "0",
		"negative": "-1",
		"not_int":  "0.5s",
	}
	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv("EVENT_POLL_INTERVAL_MS", value)

			_, err := config.Load()

			require.ErrorContains(t, err, "EVENT_POLL_INTERVAL_MS")
		})
	}
}
