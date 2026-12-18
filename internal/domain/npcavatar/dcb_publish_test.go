package npcavatar_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// 公開に満たす条件は持たない（割り当てが無くても公開できる。core#226 の決定 H）
func TestDecidePublish_PublishesWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{
		&npcavatar.PublishedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, PublishedByOperatorID: f.operatorID},
	}, events)
	require.Equal(t, []domain.Tag{npcavatar.LifecycleTag(f.id)}, events[0].WriteTags())
}

// 使用不可から公開中に戻せる
func TestDecidePublish_RepublishesARetiredNPCAvatar(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	retired := then(published, f.retire(t, published...))

	republished := then(retired, f.publish(t, retired...))

	require.Equal(t, npcavatar.StatusPublished, f.status(t, republished...))
}

// 画面の revision を古くしないため
func TestDecidePublish_EmitsNothingWhenAlreadyPublished(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.published(t)...)

	require.Empty(t, events)
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcavatar.ErrNPCAvatarNotFound},
		"deleted":      {history: fixture.deleted, want: npcavatar.ErrNPCAvatarDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
