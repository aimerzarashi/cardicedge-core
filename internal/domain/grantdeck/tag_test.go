package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

func TestNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, grantdeck.NameTag(grantdecktest.Name(t, " abc ")), grantdeck.NameTag(grantdecktest.Name(t, "ＡＢＣ")))
}
