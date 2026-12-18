package npcavatar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
)

func TestNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, npcavatar.NameTag(npcavatartest.Name(t, " fire 剣士 ")), npcavatar.NameTag(npcavatartest.Name(t, "Ｆire 剣士")))
}
