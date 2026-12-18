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

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        npcdeck.Status
		retire      bool
		want        npcdeck.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: npcdeck.StatusDraft, want: npcdeck.StatusPublished, wantChanged: true},
		"publish_retired":   {from: npcdeck.StatusRetired, want: npcdeck.StatusPublished, wantChanged: true},
		"publish_published": {from: npcdeck.StatusPublished, want: npcdeck.StatusPublished},
		"retire_published":  {from: npcdeck.StatusPublished, retire: true, want: npcdeck.StatusRetired, wantChanged: true},
		"retire_retired":    {from: npcdeck.StatusRetired, retire: true, want: npcdeck.StatusRetired},
		"retire_draft":      {from: npcdeck.StatusDraft, retire: true, want: npcdeck.StatusDraft, wantErr: npcdeck.ErrInvalidStatusTransition},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			move := tt.from.Publish
			if tt.retire {
				move = tt.from.Retire
			}

			status, changed, err := move()

			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.want, status)
			require.Equal(t, tt.wantChanged, changed)
		})
	}
}
