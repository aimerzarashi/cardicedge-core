package element_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/element"
)

func TestNewCreature_AcceptsTheFiveElements(t *testing.T) {
	for _, value := range []string{"fire", "earth", "water", "wind", "neutral"} {
		creature, err := element.NewCreature(value)

		require.NoError(t, err)
		require.Equal(t, value, creature.String())
	}
}

func TestNewCreature_RejectsMulti(t *testing.T) {
	_, err := element.NewCreature("multi")

	require.ErrorIs(t, err, element.ErrCreatureUnknown)
}
