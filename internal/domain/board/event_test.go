package board_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	publishable := f.publishable(t)
	layout := boardtest.Layout(t, boardtest.Size(t, 4, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 3, 0, "warp", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 0, 1, "base", "")},
		[]board.Connection{boardtest.Connection(t, 0, 1, 0, 0)}, boardtest.Pair(t, 0, 0, 3, 0))
	events := slices.Clone(draft)
	events = append(events, f.changeLayout(t, layout, draft...)...)
	events = append(events, f.changeDefaultRules(t, boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40), draft...)...)
	events = append(events, f.publish(t, publishable...)...)
	events = append(events, f.changeAvailability(t, master.AvailabilityUnavailable, draft...)...)
	events = append(events, f.rename(t, "砂漠", draft...)...)
	events = append(events, f.delete(t, draft...)...)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range board.Types().EventTypes {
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
