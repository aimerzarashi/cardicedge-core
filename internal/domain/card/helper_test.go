package card_test

import (
	"slices"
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

// 保存したものとして、状態と同じ境界（性能・ライフサイクルの状態）で当てる。位置は今の位置の次から振る
func saved(t *testing.T, state card.CardState, events []domain.Event) card.CardState {
	t.Helper()
	switch s := state.(type) {
	case card.Card:
		next, err := card.EvolveCard(s, recordedEvents(s.GetVersions(), s.Position+1, events...))
		require.NoError(t, err)
		return next
	case card.CardLifecycle:
		next, err := card.EvolveCardLifecycle(s, recordedEvents(s.GetVersions(), s.Position+1, events...))
		require.NoError(t, err)
		return next
	default:
		require.FailNow(t, "saved needs a registered state")
		return nil
	}
}

// 登録のイベントを位置 1 から保存したものとして、性能の境界で読む
func specOf(t *testing.T, cardID card.ID, registered []domain.Event) card.CardState {
	t.Helper()
	state, err := card.EvolveCard(card.CardSpecInitialState(cardID), recordedEvents(domain.Versions{}, 1, registered...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、ライフサイクルの状態の境界で読む
func lifecycleOf(t *testing.T, cardID card.ID, registered []domain.Event) card.CardState {
	t.Helper()
	state, err := card.EvolveCardLifecycle(card.CardLifecycleInitialState(cardID), recordedEvents(domain.Versions{}, 1, registered...))
	require.NoError(t, err)
	return state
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

// 登録して、性能の境界で読んだ状態と登録のイベントを返す
func (f fixture) registerCreature(t *testing.T) (card.CardState, domain.Event) {
	t.Helper()
	events := f.registerCreatureEvents(t)
	return specOf(t, f.id, events), events[0]
}

func (f fixture) registerCreatureEvents(t *testing.T) []domain.Event {
	t.Helper()
	events, err := card.DecideCardRegisterCreature(card.CardInitialState(f.id), card.CardRegisterCreatureCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events
}

func (f fixture) registerItem(t *testing.T) (card.CardState, domain.Event) {
	t.Helper()
	events, err := card.DecideCardRegisterItem(card.CardInitialState(f.id), card.CardRegisterItemCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return specOf(t, f.id, events), events[0]
}

func (f fixture) registerSpell(t *testing.T) (card.CardState, domain.Event) {
	t.Helper()
	events, err := card.DecideCardRegisterSpell(card.CardInitialState(f.id), card.CardRegisterSpellCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return specOf(t, f.id, events), events[0]
}

// 登録したクリーチャーを、ライフサイクルの状態の境界で読む（準備中）
func (f fixture) draftLifecycle(t *testing.T) card.CardState {
	t.Helper()
	return lifecycleOf(t, f.id, f.registerCreatureEvents(t))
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

func (f fixture) publishedLifecycle(t *testing.T) card.CardState {
	t.Helper()
	return f.publish(t, f.draftLifecycle(t))
}

func (f fixture) retiredLifecycle(t *testing.T) card.CardState {
	t.Helper()
	return f.retire(t, f.publishedLifecycle(t))
}

func cardOf(t *testing.T, state card.CardState) card.Card {
	t.Helper()
	c, ok := state.(card.Card)
	require.True(t, ok)
	return c
}

func lifecycleStatusOf(t *testing.T, state card.CardState) card.Status {
	t.Helper()
	c, ok := state.(card.CardLifecycle)
	require.True(t, ok)
	return c.Status
}

func registerName(t *testing.T, cardID card.ID, name string) []domain.Event {
	t.Helper()
	events, err := card.DecideCardNameRegister(card.CardNameState{}, card.CardNameRegisterCommand{CardID: cardID, Name: cardtest.Name(t, name)}, registeredAt)
	require.NoError(t, err)
	return events
}

// history の後に、cardID の名前を name に変える
func renameName(t *testing.T, cardID card.ID, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := card.DecideCardNameChange(nameState(t, cardID, name, history...), card.CardNameChangeCommand{CardID: cardID, Name: cardtest.Name(t, name)}, changedAt)
	require.NoError(t, err)
	return events
}

// history を位置 1 から 1 回ずつ保存したものとして、Load と同じく cardID のカードと name の名前のタグを持つイベントだけを当てる
func nameState(t *testing.T, cardID card.ID, name string, history ...domain.Event) card.CardNameState {
	t.Helper()
	read := []domain.Tag{card.CardNameOwnerTag(cardID), card.CardNameTag(cardtest.Name(t, name))}
	var loaded []domain.RecordedEvent
	for _, recorded := range recordedEvents(domain.Versions{}, 1, history...) {
		if slices.ContainsFunc(recorded.Event.Tags(), func(tag domain.Tag) bool { return slices.Contains(read, tag) }) {
			loaded = append(loaded, recorded)
		}
	}
	state, err := card.EvolveCardName(cardID, cardtest.Name(t, name), loaded)
	require.NoError(t, err)
	return state
}
