package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

func TestGrantDeckNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, grantdeck.GrantDeckNameTag(grantdecktest.Name(t, " abc ")), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "ＡＢＣ")))
}
