package card_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredAt = time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         card.ID
	operatorID operator.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: cardtest.ID(t, 20), operatorID: operatorID}
}

type decideFunc[C any] func(card.CardState, C, time.Time) ([]domain.Event, error)

// Decide して、出たイベントを 1 回の保存として当てる（自分のタグの版が 1 つ進む）。変わらない操作ではイベントが無く、状態も版もそのまま
func apply[C any](t *testing.T, state card.CardState, decide decideFunc[C], cmd C) (card.CardState, []domain.Event) {
	t.Helper()
	events, err := decide(state, cmd, changedAt)
	require.NoError(t, err)
	if len(events) == 0 {
		return state, events
	}
	return saved(t, state, events), events
}

// 保存したものとして当てる。位置は今の位置の次から振る
func saved(t *testing.T, state card.CardState, events []domain.Event) card.CardState {
	t.Helper()
	var position int64
	if c, ok := state.(card.Card); ok {
		position = c.Position
	}
	next, err := card.EvolveCard(state, recordedEvents(state.GetVersions(), position+1, events...))
	require.NoError(t, err)
	return next
}

// ストアの Save と同じく、タグごとに読んだ最後の版（無ければ 0）から 1 つずつ版を振って記録する。位置は firstPosition から 1 つずつ振る
func recordedEvents(versions domain.Versions, firstPosition int64, events ...domain.Event) []domain.RecordedEvent {
	last := domain.NewVersions()
	for tag, version := range versions {
		last[tag] = version
	}
	recorded := make([]domain.RecordedEvent, len(events))
	for i, event := range events {
		var tags []domain.RecordedTag
		for _, tag := range event.Tags() {
			last[tag]++
			tags = append(tags, domain.RecordedTag{Tag: tag, Version: last[tag]})
		}
		recorded[i] = domain.RecordedEvent{Position: firstPosition + int64(i), Event: event, Tags: tags}
	}
	return recorded
}

func (f fixture) registerCreature(t *testing.T) (card.CardState, domain.Event) {
	t.Helper()
	events, err := card.DecideCardRegisterCreature(card.CardInitialState(f.id), card.CardRegisterCreatureCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return saved(t, card.CardInitialState(f.id), events), events[0]
}

func (f fixture) registerItem(t *testing.T) (card.CardState, domain.Event) {
	t.Helper()
	events, err := card.DecideCardRegisterItem(card.CardInitialState(f.id), card.CardRegisterItemCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return saved(t, card.CardInitialState(f.id), events), events[0]
}

func (f fixture) registerSpell(t *testing.T) (card.CardState, domain.Event) {
	t.Helper()
	events, err := card.DecideCardRegisterSpell(card.CardInitialState(f.id), card.CardRegisterSpellCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return saved(t, card.CardInitialState(f.id), events), events[0]
}

func (f fixture) publish(t *testing.T, state card.CardState) card.CardState {
	t.Helper()
	next, events := apply(t, state, card.DecideCardPublish, card.CardPublishCommand{PublishedByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) retire(t *testing.T, state card.CardState) card.CardState {
	t.Helper()
	next, events := apply(t, state, card.DecideCardRetire, card.CardRetireCommand{RetiredByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) publishedCreature(t *testing.T) card.CardState {
	t.Helper()
	registered, _ := f.registerCreature(t)
	return f.publish(t, registered)
}

func (f fixture) retiredCreature(t *testing.T) card.CardState {
	t.Helper()
	return f.retire(t, f.publishedCreature(t))
}

func cardOf(t *testing.T, state card.CardState) card.Card {
	t.Helper()
	c, ok := state.(card.Card)
	require.True(t, ok)
	return c
}
