package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
)

// 公開はレイアウトを見ないので、拠点もチェックポイントも無いボードも公開できる（条件は使うとき・選ぶときに確かめる。2026-12-12 オーナー。core#226）
func TestDecidePublish_PublishesWithoutCheckingTheLayout(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&board.PublishedEvent{EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{board.LifecycleTag(f.id)}, events[0].WriteTags())
	require.Equal(t, board.StatusPublished, f.status(t, then(f.draft(t), events)...))
}

// 画面で見た revision を古くしないため
func TestDecidePublish_EmitsNothingWhenAlreadyPublished(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.published(t)...)

	require.Empty(t, events)
}

func TestDecidePublish_PublishesRetiredAgain(t *testing.T) {
	f := newFixture(t)
	retired := f.retired(t)

	events := f.publish(t, retired...)

	require.Len(t, events, 1)
	require.Equal(t, board.StatusPublished, f.status(t, then(retired, events)...))
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: unregistered, want: board.ErrBoardNotFound},
		"deleted":      {history: fixture.deleted, want: board.ErrBoardDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
