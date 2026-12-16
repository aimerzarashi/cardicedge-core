package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

func TestDecideCardRetire_EmitsRetiredEventFromPublished(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)

	events := f.retire(t, history...)

	require.Equal(t, []domain.Event{&card.CardRetiredEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, RetiredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, card.StatusRetired, f.status(t, then(history, events)...))
}

func TestDecideCardRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := card.DecideCardRetire(evolve(t, card.CardRetireBoundary(f.id), f.draft(t)...), card.CardRetireCommand{CardID: f.id}, changedAt)

	require.ErrorIs(t, err, card.ErrInvalidStatusTransition)
}
