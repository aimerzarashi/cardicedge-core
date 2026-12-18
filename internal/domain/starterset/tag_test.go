package starterset_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

func TestNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(
		t,
		starterset.NameTag(startersettest.Name(t, " starter セット ")),
		starterset.NameTag(startersettest.Name(t, "Ｓtarter セット")),
	)
}
