package starterset_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := starterset.NewName("  スターターセット  ")
	require.NoError(t, err)
	require.Equal(t, "スターターセット", name.String())

	_, err = starterset.NewName(strings.Repeat("あ", starterset.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: starterset.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", starterset.MaxNameLength+1), want: starterset.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := starterset.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
