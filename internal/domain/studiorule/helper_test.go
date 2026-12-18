package studiorule_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

var (
	registeredAt = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         studiorule.ID
	operatorID operator.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	studioRuleID, idErr := studiorule.NewID(7)
	require.NoError(t, idErr)
	operatorID, operatorErr := operator.NewID(10)
	require.NoError(t, operatorErr)
	return fixture{id: studioRuleID, operatorID: operatorID}
}

// 同じオペレーターで操作する、ほかの ID のルール
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	studioRuleID, err := studiorule.NewID(value)
	require.NoError(t, err)
	f.id = studioRuleID
	return f
}

func name(t *testing.T, value string) studiorule.Name {
	t.Helper()
	studioRuleName, err := studiorule.NewName(value)
	require.NoError(t, err)
	return studioRuleName
}

func boardSpecOf(t *testing.T, minSize, maxSize int) studiorule.BoardSpec {
	t.Helper()
	minValue, minErr := board.NewMinSize(minSize)
	require.NoError(t, minErr)
	maxValue, maxErr := board.NewMaxSize(maxSize)
	require.NoError(t, maxErr)
	sizeRange, rangeErr := board.NewSizeRange(minValue, maxValue)
	require.NoError(t, rangeErr)
	return studiorule.BoardSpec{Size: sizeRange}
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

func (f fixture) registerCommand(t *testing.T, value string) studiorule.RegisterCommand {
	t.Helper()
	return studiorule.RegisterCommand{StudioRuleID: f.id, PublicID: publicID, Name: name(t, value)}
}

func (f fixture) registered(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "デフォルト")
}

func (f fixture) boardSpecCommand(t *testing.T, minSize, maxSize int) studiorule.ChangeBoardSpecCommand {
	t.Helper()
	return studiorule.ChangeBoardSpecCommand{
		StudioRuleID: f.id, Spec: boardSpecOf(t, minSize, maxSize), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) changeBoardSpec(
	t *testing.T, command studiorule.ChangeBoardSpecCommand, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}
