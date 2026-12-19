package presetdeck_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := presetdeck.NewName(" 火のデッキ ")
	require.NoError(t, err)
	require.Equal(t, "火のデッキ", name.String())

	_, err = presetdeck.NewName(strings.Repeat("あ", presetdeck.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: presetdeck.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", presetdeck.MaxNameLength+1), want: presetdeck.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := presetdeck.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
