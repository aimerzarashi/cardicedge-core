package npcavatar_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	publishable := f.publishable(t)
	withDecks := then(draft, publishedDecks(t, 1, 2))
	withMindsets := then(draft, publishedMindsets(t, 1, 2))
	assignedDecks := then(withDecks, f.setDecks(t, f.setDecksCommand(t, 1), withDecks...))
	assignedMindsets := then(withMindsets, f.setMindsets(t, f.setMindsetsCommand(t, 1), withMindsets...))
	events := slices.Concat(
		draft,
		f.setDecks(t, f.setDecksCommand(t, 1), withDecks...),
		f.setDecks(t, f.setDecksCommand(t, 2), assignedDecks...),
		f.setMindsets(t, f.setMindsetsCommand(t, 1), withMindsets...),
		f.setMindsets(t, f.setMindsetsCommand(t, 2), assignedMindsets...),
		f.publish(t, publishable...),
		f.changeAvailability(t, master.AvailabilityUnavailable, draft...),
		f.rename(t, "森の番人", draft...),
		f.delete(t, draft...),
	)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range npcavatar.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}
	covered := map[domain.EventName]bool{}
	for _, event := range events {
		covered[event.EventType()] = true
	}

	require.Len(t, covered, len(decoders))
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
