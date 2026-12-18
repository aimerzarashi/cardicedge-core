package npcdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
)

func TestDecideStatus_MovesAndIgnoresTheSameStatus(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	republished := f.publish(t, published...)
	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	reretired := f.retire(t, retired...)

	require.Equal(t, npcdeck.StatusPublished, f.status(t, published...))
	require.Empty(t, republished)
	require.Equal(t, []domain.Event{&npcdeck.RetiredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, npcdeck.StatusRetired, f.status(t, retired...))
	require.Empty(t, reretired)
}
