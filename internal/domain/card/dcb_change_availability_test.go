package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// 使用可否は公開したことが無くても変えられ、使用可否のタグだけを書く（公開・中身の画面を古くしない）
func TestDecideChangeAvailability_SwitchesBothWays(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	unavailable := f.changeAvailability(t, master.AvailabilityUnavailable, history...)
	available := f.changeAvailability(t, master.AvailabilityAvailable, then(history, unavailable)...)

	require.Equal(t, []domain.Event{&card.AvailabilityChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id,
		Availability: master.AvailabilityUnavailable, ChangedByOperatorID: f.operatorID,
	}}, unavailable)
	require.Equal(t, []domain.Event{&card.AvailabilityChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id,
		Availability: master.AvailabilityAvailable, ChangedByOperatorID: f.operatorID,
	}}, available)
	require.Equal(t, []domain.Tag{card.AvailabilityTag(f.id)}, unavailable[0].WriteTags())
}

func TestDecideChangeAvailability_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)

	events := f.changeAvailability(t, master.AvailabilityAvailable, f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideChangeAvailability_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)
	command := card.ChangeAvailabilityCommand{CardID: f.id, Availability: master.AvailabilityUnavailable}

	_, err := command.Decide(evolve(t, command), changedAt)

	require.ErrorIs(t, err, card.ErrCardNotFound)
}
