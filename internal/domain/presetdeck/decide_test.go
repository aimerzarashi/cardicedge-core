package presetdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

func TestDecideStatus_MovesAndIgnoresTheSameStatus(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	republished := f.publish(t, published...)
	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	reretired := f.retire(t, retired...)

	require.Equal(t, presetdeck.StatusPublished, f.status(t, published...))
	require.Empty(t, republished)
	require.Equal(t, []domain.Event{&presetdeck.RetiredEvent{EventMeta: domain.NewEventMeta(changedAt), PresetDeckID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, presetdeck.StatusRetired, f.status(t, retired...))
	require.Empty(t, reretired)
}
