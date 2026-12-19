package npcmindset_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := npcmindset.NewName("  育成型  ")
	require.NoError(t, err)
	require.Equal(t, "育成型", name.String())

	_, err = npcmindset.NewName(strings.Repeat("あ", npcmindset.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: npcmindset.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", npcmindset.MaxNameLength+1), want: npcmindset.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcmindset.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestNewWeight_AcceptsZeroToOneHundredOnly(t *testing.T) {
	tests := map[string]struct {
		value int
		want  error
	}{
		"negative":         {value: -1, want: npcmindset.ErrWeightOutOfRange},
		"zero":             {value: 0},
		"one":              {value: 1},
		"upper_limit":      {value: 100},
		"over_upper_limit": {value: 101, want: npcmindset.ErrWeightOutOfRange},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			weight, err := npcmindset.NewWeight(tt.value)

			require.ErrorIs(t, err, tt.want)
			if tt.want == nil {
				require.Equal(t, tt.value, weight.Int())
			}
		})
	}
}

func TestNewCriterion_AcceptsEveryCriterionAndRejectsAnUnknownValue(t *testing.T) {
	for _, criterion := range npcmindset.Criteria() {
		t.Run(string(criterion), func(t *testing.T) {
			made, err := npcmindset.NewCriterion(string(criterion))

			require.NoError(t, err)
			require.Equal(t, criterion, made)
		})
	}

	_, err := npcmindset.NewCriterion("unknown")
	require.ErrorIs(t, err, npcmindset.ErrCriterionUnknown)
}

func TestDefaultWeights_HaveEveryActionAndCriterionWithOne(t *testing.T) {
	actions := npcmindset.DefaultActionWeights()
	criteria := npcmindset.DefaultCriterionWeights()

	require.Len(t, actions, len(matchaction.Actions()))
	for _, action := range matchaction.Actions() {
		require.Equal(t, 1, actions[action].Int())
	}
	require.Len(t, criteria, len(npcmindset.Criteria()))
	for _, criterion := range npcmindset.Criteria() {
		require.Equal(t, 1, criteria[criterion].Int())
	}
}
