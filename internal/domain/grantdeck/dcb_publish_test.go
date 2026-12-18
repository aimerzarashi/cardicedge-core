package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

// 公開はカードの構成を見ないので、空のデッキも公開できる（合計は使うときに確かめる。2026-12-11 オーナー。core#223）
func TestDecidePublish_PublishesWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&grantdeck.PublishedEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{grantdeck.LifecycleTag(f.id)}, events[0].WriteTags())
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: grantdeck.ErrGrantDeckNotFound},
		"deleted":      {history: fixture.deleted, want: grantdeck.ErrGrantDeckDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
