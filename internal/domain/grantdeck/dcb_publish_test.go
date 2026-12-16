package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

// 公開はカードの構成を見ないので、空のデッキも公開できる（合計は使うときに確かめる。2026-12-11 オーナー。core#223）
func TestDecideGrantDeckPublish_PublishesWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckLifecycleTag(f.id)}, events[0].Tags())
}
