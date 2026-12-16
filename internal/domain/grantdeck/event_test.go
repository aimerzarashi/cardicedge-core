package grantdeck_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestGrantDeckEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	published := f.published(t)
	events := slices.Clone(draft)
	events = append(events, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 3, 2: 2}), then(draft, publishedCards(t, 1, 2))...)...)
	events = append(events, f.publish(t, draft...)...)
	events = append(events, f.retire(t, published...)...)
	events = append(events, f.rename(t, "炎のデッキ", draft...)...)
	events = append(events, f.delete(t, draft...)...)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range grantdeck.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}

	require.Len(t, events, len(decoders))
	for _, event := range events {
		t.Run(event.EventType().String(), func(t *testing.T) {
			payload, err := domain.MarshalPayload(event)
			require.NoError(t, err)

			restored, err := decoders[event.EventType()](event.GetMeta(), event.SchemaVersion(), payload)

			require.NoError(t, err)
			require.Equal(t, event, restored)
		})
	}
}
