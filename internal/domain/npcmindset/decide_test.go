package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

func TestDecideStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	republished := f.publish(t, published...)
	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	reretired := f.retire(t, retired...)
	publishedAgain := f.publish(t, retired...)

	require.Equal(t, npcmindset.StatusPublished, f.status(t, published...))
	require.Empty(t, republished)
	require.Equal(t, []domain.Event{&npcmindset.RetiredEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, RetiredByOperatorID: f.operatorID,
	}}, retiredEvents)
	require.Equal(t, npcmindset.StatusRetired, f.status(t, retired...))
	require.Empty(t, reretired)
	require.Len(t, publishedAgain, 1)
	require.Equal(t, npcmindset.StatusPublished, f.status(t, then(retired, publishedAgain)...))
}
