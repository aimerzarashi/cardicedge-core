package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

func TestNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(
		t, npcmindset.NameTag(npcmindsettest.Name(t, " fire 型 ")), npcmindset.NameTag(npcmindsettest.Name(t, "Ｆire 型")),
	)
}
