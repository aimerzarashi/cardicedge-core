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

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        starterset.Status
		retire      bool
		want        starterset.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: starterset.StatusDraft, want: starterset.StatusPublished, wantChanged: true},
		"publish_retired":   {from: starterset.StatusRetired, want: starterset.StatusPublished, wantChanged: true},
		"publish_published": {from: starterset.StatusPublished, want: starterset.StatusPublished},
		"retire_published": {
			from: starterset.StatusPublished, retire: true, want: starterset.StatusRetired, wantChanged: true,
		},
		"retire_retired": {from: starterset.StatusRetired, retire: true, want: starterset.StatusRetired},
		"retire_draft": {
			from: starterset.StatusDraft, retire: true, want: starterset.StatusDraft,
			wantErr: starterset.ErrInvalidStatusTransition,
		},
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

func TestNewStatus_RejectsAnUnknownValue(t *testing.T) {
	_, err := starterset.NewStatus("archived")

	require.ErrorIs(t, err, starterset.ErrStatusUnknown)
}
