package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
)

func TestDecidePublish_EmitsPublishedEventFromDraftAndRetired(t *testing.T) {
	tests := []struct {
		name    string
		history func(t *testing.T, f fixture) []domain.Event
	}{
		{name: "draft", history: func(t *testing.T, f fixture) []domain.Event { return f.draft(t) }},
		{name: "retired", history: func(t *testing.T, f fixture) []domain.Event { return f.retired(t) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			history := tt.history(t, f)

			events := f.publish(t, history...)

			require.Equal(t, []domain.Event{&card.PublishedEvent{
				EventMeta: domain.NewEventMeta(changedAt), CardID: f.id, PublishedByOperatorID: f.operatorID,
			}}, events)
			require.Equal(t, card.StatusPublished, f.status(t, then(history, events)...))
		})
	}
}

func TestDecidePublish_RejectsCardNotRegistered(t *testing.T) {
	f := newFixture(t)
	command := card.PublishCommand{CardID: f.id}

	_, err := command.Decide(evolve(t, command), changedAt)

	require.ErrorIs(t, err, card.ErrCardNotFound)
}

// 公開は性能を見ない（効果の無いスペルも公開できる。使えるかは選ぶときに確かめる。core#223）
func TestDecidePublish_PublishesSpellWithoutEffect(t *testing.T) {
	f := newFixture(t)
	history := f.registerSpell(t, "雷")

	events := f.publish(t, history...)

	require.Equal(t, card.StatusPublished, f.status(t, then(history, events)...))
}
