package starterset_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// 使用不可は公開の枠を空けるので、公開の枠のタグも書く
func TestDecideRetire_RetiresThePublishedAndFreesThePublicationSlot(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	events := f.retire(t, published...)

	require.Equal(t, starterset.StatusPublished, f.status(t, published...))
	require.Equal(t, []domain.Event{
		&starterset.RetiredEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, RetiredByOperatorID: f.operatorID,
		},
	}, events)
	require.Equal(t, []domain.Tag{starterset.LifecycleTag(f.id), starterset.PublicationTag()}, events[0].WriteTags())
	require.Equal(t, starterset.StatusRetired, f.status(t, then(published, events)...))
}

func TestDecideRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.retireCommand(), f.draft(t)...)

	require.ErrorIs(t, err, starterset.ErrInvalidStatusTransition)
}

func TestDecideRetire_EmitsNothingWhenAlreadyRetired(t *testing.T) {
	f := newFixture(t)

	events := f.retire(t, f.retired(t)...)

	require.Empty(t, events)
}

func TestDecideRetire_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: noHistory, want: starterset.ErrStarterSetNotFound},
		"deleted":      {history: fixture.deleted, want: starterset.ErrStarterSetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.retireCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
