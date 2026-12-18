package npcdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
)

func TestNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, npcdeck.NameTag(npcdecktest.Name(t, " abc ")), npcdeck.NameTag(npcdecktest.Name(t, "ＡＢＣ")))
}
