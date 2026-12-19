package starterset_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	publishable := f.publishable(t)
	withUnlockPresetDecks := then(draft, publishedPresetDecks(t, 1, 2))
	withBoards := then(draft, publishedBoards(t, 1, 2))
	withNPCAvatars := then(draft, publishedNPCAvatars(t, 1, 2))
	assignedUnlockPresetDecks := then(withUnlockPresetDecks, f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1), withUnlockPresetDecks...))
	assignedBoards := then(withBoards, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), withBoards...))
	assignedNPCAvatars := then(
		withNPCAvatars, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), withNPCAvatars...),
	)
	events := slices.Concat(
		draft,
		f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1), withUnlockPresetDecks...),
		f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 2), assignedUnlockPresetDecks...),
		f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), withBoards...),
		f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 2), assignedBoards...),
		f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), withNPCAvatars...),
		f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 2), assignedNPCAvatars...),
		f.publish(t, publishable...),
		f.changeAvailability(t, master.AvailabilityUnavailable, draft...),
		f.rename(t, "別のセット", draft...),
		f.delete(t, draft...),
	)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range starterset.Types().EventTypes {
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
