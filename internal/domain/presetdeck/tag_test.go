package presetdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
)

func TestNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, presetdeck.NameTag(presetdecktest.Name(t, " abc ")), presetdeck.NameTag(presetdecktest.Name(t, "ＡＢＣ")))
}
