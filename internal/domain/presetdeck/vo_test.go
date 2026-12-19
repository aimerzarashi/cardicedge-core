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

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        presetdeck.Status
		retire      bool
		want        presetdeck.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: presetdeck.StatusDraft, want: presetdeck.StatusPublished, wantChanged: true},
		"publish_retired":   {from: presetdeck.StatusRetired, want: presetdeck.StatusPublished, wantChanged: true},
		"publish_published": {from: presetdeck.StatusPublished, want: presetdeck.StatusPublished},
		"retire_published":  {from: presetdeck.StatusPublished, retire: true, want: presetdeck.StatusRetired, wantChanged: true},
		"retire_retired":    {from: presetdeck.StatusRetired, retire: true, want: presetdeck.StatusRetired},
		"retire_draft":      {from: presetdeck.StatusDraft, retire: true, want: presetdeck.StatusDraft, wantErr: presetdeck.ErrInvalidStatusTransition},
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
