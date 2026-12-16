package grantdeck_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := grantdeck.NewName(" 火のデッキ ")
	require.NoError(t, err)
	require.Equal(t, "火のデッキ", name.String())

	_, err = grantdeck.NewName(strings.Repeat("あ", grantdeck.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: grantdeck.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", grantdeck.MaxNameLength+1), want: grantdeck.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := grantdeck.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        grantdeck.Status
		retire      bool
		want        grantdeck.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: grantdeck.StatusDraft, want: grantdeck.StatusPublished, wantChanged: true},
		"publish_retired":   {from: grantdeck.StatusRetired, want: grantdeck.StatusPublished, wantChanged: true},
		"publish_published": {from: grantdeck.StatusPublished, want: grantdeck.StatusPublished},
		"retire_published":  {from: grantdeck.StatusPublished, retire: true, want: grantdeck.StatusRetired, wantChanged: true},
		"retire_retired":    {from: grantdeck.StatusRetired, retire: true, want: grantdeck.StatusRetired},
		"retire_draft":      {from: grantdeck.StatusDraft, retire: true, want: grantdeck.StatusDraft, wantErr: grantdeck.ErrInvalidStatusTransition},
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
