package gamerule_test

import (
	"slices"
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
	gameRuleID, idErr := gamerule.NewID(7)
	require.NoError(t, idErr)
	operatorID, operatorErr := operator.NewID(10)
	require.NoError(t, operatorErr)
	return fixture{id: gameRuleID, operatorID: operatorID}
}

// 同じオペレーターで操作する、ほかの ID のルール
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	gameRuleID, err := gamerule.NewID(value)
	require.NoError(t, err)
	f.id = gameRuleID
	return f
}

func name(t *testing.T, value string) gamerule.Name {
	t.Helper()
	gameRuleName, err := gamerule.NewName(value)
	require.NoError(t, err)
	return gameRuleName
}

// history を位置 1 から保存したものとして、ストアの Save と同じくタグごとに版を 1 から振る
func recordedEvents(history ...domain.Event) []domain.RecordedEvent {
	last := domain.NewVersions()
	recorded := make([]domain.RecordedEvent, len(history))
	for i, event := range history {
		var tags []domain.RecordedTag
		for _, tag := range event.WriteTags() {
			last[tag]++
			tags = append(tags, domain.RecordedTag{Tag: tag, Version: last[tag]})
		}
		recorded[i] = domain.RecordedEvent{Position: int64(i + 1), Event: event, Tags: tags}
	}
	return recorded
}

// Load と同じく、渡したタグのどれかを持つイベントだけを返す（コマンドを作らない読み出しの確かめにも使う）
func loadTags(tags []domain.Tag, history ...domain.Event) []domain.RecordedEvent {
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if slices.ContainsFunc(recorded.Event.WriteTags(), func(tag domain.Tag) bool { return slices.Contains(tags, tag) }) {
			events = append(events, recorded)
		}
	}
	return events
}

// Load と同じく、コマンドが読むタグのどれかを持つイベントだけを返す
func load[S any](command domain.Command[S], history ...domain.Event) []domain.RecordedEvent {
	return loadTags(slices.Concat(command.RevisionTags(), command.ReferenceTags()), history...)
}

func evolve[S any](t *testing.T, command domain.Command[S], history ...domain.Event) S {
	t.Helper()
	state, err := command.Evolve(load(command, history...))
	require.NoError(t, err)
	return state
}

// history の後に、コマンドが読んで判断する（判断の誤りを確かめるテストは decideError）
func decide[S any](t *testing.T, command domain.Command[S], history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := command.Decide(evolve(t, command, history...), changedAt)
	require.NoError(t, err)
	return events
}

func decideError[S any](t *testing.T, command domain.Command[S], history ...domain.Event) error {
	t.Helper()
	_, err := command.Decide(evolve(t, command, history...), changedAt)
	return err
}

func then(history []domain.Event, events []domain.Event) []domain.Event {
	return append(slices.Clone(history), events...)
}

// 登録した後の記録（登録と名前の登録の 2 つのイベント）
func (f fixture) register(t *testing.T, value string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.registerCommand(t, value), history...)
}

func (f fixture) registerCommand(t *testing.T, value string) gamerule.RegisterCommand {
	t.Helper()
	return gamerule.RegisterCommand{GameRuleID: f.id, PublicID: publicID, Name: name(t, value)}
}

func (f fixture) registered(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "デフォルト")
}

func (f fixture) playerSpecCommand(t *testing.T, maxDecks int) gamerule.ChangePlayerSpecCommand {
	t.Helper()
	spec := gamerule.DefaultPlayerSpec()
	decks, err := player.NewMaxDecks(maxDecks)
	require.NoError(t, err)
	spec.MaxDecks = decks
	return gamerule.ChangePlayerSpecCommand{GameRuleID: f.id, Spec: spec, ChangedByOperatorID: f.operatorID}
}

func (f fixture) matchSpecCommand(t *testing.T, maxHandCards int) gamerule.ChangeMatchSpecCommand {
	t.Helper()
	spec := gamerule.DefaultMatchSpec()
	handCards, err := gamerule.NewMaxHandCards(maxHandCards)
	require.NoError(t, err)
	spec.MaxHandCards = handCards
	return gamerule.ChangeMatchSpecCommand{GameRuleID: f.id, Spec: spec, ChangedByOperatorID: f.operatorID}
}

func (f fixture) changePlayerSpec(
	t *testing.T, command gamerule.ChangePlayerSpecCommand, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}

func (f fixture) changeMatchSpec(
	t *testing.T, command gamerule.ChangeMatchSpecCommand, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}
