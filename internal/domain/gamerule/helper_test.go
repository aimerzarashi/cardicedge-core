package gamerule_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/player"
)

var (
	registeredAt = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         gamerule.ID
	operatorID operator.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	gameRuleID, err := gamerule.NewID(7)
	require.NoError(t, err)
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: gameRuleID, operatorID: operatorID}
}

func (f fixture) registerEvent(t *testing.T) domain.Event {
	t.Helper()
	events, err := gamerule.DecideGameRuleRegister(gamerule.GameRuleInitialState(f.id), gamerule.GameRuleRegisterCommand{PublicID: publicID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events[0]
}

// 登録のイベントを位置 1 から保存したものとして、プレイヤーの spec の境界で読む
func (f fixture) playerSpec(t *testing.T) gamerule.GameRuleState {
	t.Helper()
	state, err := gamerule.EvolveGameRulePlayerSpec(gamerule.GameRulePlayerSpecInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvent(t)))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、対戦の spec の境界で読む
func (f fixture) matchSpec(t *testing.T) gamerule.GameRuleState {
	t.Helper()
	state, err := gamerule.EvolveGameRuleMatchSpec(gamerule.GameRuleMatchSpecInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvent(t)))
	require.NoError(t, err)
	return state
}

func (f fixture) changePlayerSpecEvent(t *testing.T, maxDecks int) domain.Event {
	t.Helper()
	spec := gamerule.DefaultPlayerSpec()
	decks, err := player.NewMaxDecks(maxDecks)
	require.NoError(t, err)
	spec.MaxDecks = decks
	events, err := gamerule.DecideGameRuleChangePlayerSpec(f.playerSpec(t), gamerule.GameRuleChangePlayerSpecCommand{Spec: spec, ChangedByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events[0]
}

func (f fixture) changeMatchSpecEvent(t *testing.T, maxHandCards int) domain.Event {
	t.Helper()
	spec := gamerule.DefaultMatchSpec()
	handCards, err := gamerule.NewMaxHandCards(maxHandCards)
	require.NoError(t, err)
	spec.MaxHandCards = handCards
	events, err := gamerule.DecideGameRuleChangeMatchSpec(f.matchSpec(t), gamerule.GameRuleChangeMatchSpecCommand{Spec: spec, ChangedByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events[0]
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
