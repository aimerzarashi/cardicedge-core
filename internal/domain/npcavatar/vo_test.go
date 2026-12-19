package npcavatar_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := npcavatar.NewName("  ゴリガン  ")
	require.NoError(t, err)
	require.Equal(t, "ゴリガン", name.String())

	_, err = npcavatar.NewName(strings.Repeat("あ", npcavatar.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: npcavatar.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", npcavatar.MaxNameLength+1), want: npcavatar.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcavatar.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
