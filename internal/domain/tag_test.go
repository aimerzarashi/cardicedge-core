package domain_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func TestNewHashedTagValue_MatchesOnlySameValue(t *testing.T) {
	value := domain.NewHashedTagValue("alice@example.com")

	require.Equal(t, value, domain.NewHashedTagValue("alice@example.com"))
	require.NotEqual(t, value, domain.NewHashedTagValue("bob@example.com"))
}

func TestNewHashedTagValue_HidesValueBehindMethodName(t *testing.T) {
	value := domain.NewHashedTagValue("alice@example.com")

	require.Regexp(t, regexp.MustCompile(`^sha256:[0-9a-f]{64}$`), value.String())
	require.NotContains(t, value.String(), "alice")
}
