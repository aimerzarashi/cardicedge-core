package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

func TestDecideRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := grantdeck.DecideRetire(evolve(t, grantdeck.RetireBoundary(f.id), f.draft(t)...), grantdeck.RetireCommand{GrantDeckID: f.id}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidStatusTransition)
}
