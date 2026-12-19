package npcmindset_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 使用可否は公開したことが無くても変えられ、使用可否のタグだけを書く（公開・重みの画面を古くしない）
func TestDecideChangeAvailability_SwitchesBothWays(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	unavailable := f.changeAvailability(t, master.AvailabilityUnavailable, history...)
	available := f.changeAvailability(t, master.AvailabilityAvailable, then(history, unavailable)...)

	require.Equal(t, []domain.Event{&npcmindset.AvailabilityChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id,
		Availability: master.AvailabilityUnavailable, ChangedByOperatorID: f.operatorID,
	}}, unavailable)
	require.Equal(t, []domain.Event{&npcmindset.AvailabilityChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id,
		Availability: master.AvailabilityAvailable, ChangedByOperatorID: f.operatorID,
	}}, available)
	require.Equal(t, []domain.Tag{npcmindset.AvailabilityTag(f.id)}, unavailable[0].WriteTags())
	require.Equal(t, master.AvailabilityUnavailable, f.availability(t, then(history, unavailable)...))
	require.Equal(t, master.AvailabilityAvailable, f.availability(t, then(then(history, unavailable), available)...))
}

func TestDecideChangeAvailability_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)

	events := f.changeAvailability(t, master.AvailabilityAvailable, f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideChangeAvailability_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcmindset.ErrNPCMindsetNotFound},
		"deleted":      {history: fixture.deleted, want: npcmindset.ErrNPCMindsetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.changeAvailabilityCommand(master.AvailabilityUnavailable), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
