package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

func TestDecideGrantDeckRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := grantdeck.DecideGrantDeckRetire(evolve(t, grantdeck.GrantDeckRetireBoundary(f.id), f.draft(t)...), grantdeck.GrantDeckRetireCommand{GrantDeckID: f.id}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidStatusTransition)
}
