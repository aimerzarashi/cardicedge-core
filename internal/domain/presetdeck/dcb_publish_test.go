package presetdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

// 公開はカードの構成を見ないので、空のデッキも公開できる（合計は使うときに確かめる。2026-12-11 オーナー。core#223）
func TestDecidePublish_PublishesWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&presetdeck.PublishedEvent{EventMeta: domain.NewEventMeta(changedAt), PresetDeckID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{presetdeck.LifecycleTag(f.id)}, events[0].WriteTags())
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: presetdeck.ErrPresetDeckNotFound},
		"deleted":      {history: fixture.deleted, want: presetdeck.ErrPresetDeckDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
