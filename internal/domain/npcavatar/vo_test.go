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

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        npcavatar.Status
		retire      bool
		want        npcavatar.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: npcavatar.StatusDraft, want: npcavatar.StatusPublished, wantChanged: true},
		"publish_retired":   {from: npcavatar.StatusRetired, want: npcavatar.StatusPublished, wantChanged: true},
		"publish_published": {from: npcavatar.StatusPublished, want: npcavatar.StatusPublished},
		"retire_published":  {from: npcavatar.StatusPublished, retire: true, want: npcavatar.StatusRetired, wantChanged: true},
		"retire_retired":    {from: npcavatar.StatusRetired, retire: true, want: npcavatar.StatusRetired},
		"retire_draft": {
			from: npcavatar.StatusDraft, retire: true, want: npcavatar.StatusDraft, wantErr: npcavatar.ErrInvalidStatusTransition,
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
	_, err := npcavatar.NewStatus("archived")

	require.ErrorIs(t, err, npcavatar.ErrStatusUnknown)
}
