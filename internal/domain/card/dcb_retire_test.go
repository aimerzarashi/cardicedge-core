package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

func TestDecideRetire_EmitsRetiredEventFromPublished(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)

	events := f.retire(t, history...)

	require.Equal(t, []domain.Event{&card.RetiredEvent{
		EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, RetiredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, card.StatusRetired, f.status(t, then(history, events)...))
}

func TestDecideRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := card.DecideRetire(evolve(t, card.RetireBoundary(f.id), f.draft(t)...), card.RetireCommand{CardID: f.id}, changedAt)

	require.ErrorIs(t, err, card.ErrInvalidStatusTransition)
}
