package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 公開に満たす条件は無い
func TestDecidePublish_PublishesTheDraft(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&npcmindset.PublishedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id, PublishedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcmindset.LifecycleTag(f.id)}, events[0].WriteTags())
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcmindset.ErrNPCMindsetNotFound},
		"deleted":      {history: fixture.deleted, want: npcmindset.ErrNPCMindsetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
