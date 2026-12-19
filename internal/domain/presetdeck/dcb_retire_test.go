package presetdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

func TestDecideRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.retireCommand(), f.draft(t)...)

	require.ErrorIs(t, err, presetdeck.ErrInvalidStatusTransition)
}

func TestDecideRetire_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: presetdeck.ErrPresetDeckNotFound},
		"deleted":      {history: fixture.deleted, want: presetdeck.ErrPresetDeckDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.retireCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
