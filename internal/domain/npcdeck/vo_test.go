package npcdeck_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := npcdeck.NewName(" 火のデッキ ")
	require.NoError(t, err)
	require.Equal(t, "火のデッキ", name.String())

	_, err = npcdeck.NewName(strings.Repeat("あ", npcdeck.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: npcdeck.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", npcdeck.MaxNameLength+1), want: npcdeck.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcdeck.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
