package npcmindset_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	events := slices.Clone(draft)
	events = append(events, f.setActionWeights(t, aggressiveActionWeights(t), draft...)...)
	events = append(events, f.setCriterionWeights(t, aggressiveCriterionWeights(t), draft...)...)
	events = append(events, f.publish(t, draft...)...)
	events = append(events, f.changeAvailability(t, master.AvailabilityUnavailable, draft...)...)
	events = append(events, f.rename(t, "侵略型", draft...)...)
	events = append(events, f.delete(t, draft...)...)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range npcmindset.Types().EventTypes {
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
