package operator_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredAt = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
)

func operatorID(t *testing.T, value int64) operator.ID {
	t.Helper()
	id, err := operator.NewID(value)
	require.NoError(t, err)
	return id
}

func email(t *testing.T, value string) operator.Email {
	t.Helper()
	e, err := operator.NewEmail(value)
	require.NoError(t, err)
	return e
}

func account(t *testing.T, subjectValue string) operator.Account {
	t.Helper()
	issuer, issuerErr := operator.NewIssuer("https://issuer.example.com")
	require.NoError(t, issuerErr)
	subject, subjectErr := operator.NewSubject(subjectValue)
	require.NoError(t, subjectErr)
	return operator.Account{Issuer: issuer, Subject: subject}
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

func readTags[S any](command domain.Command[S]) []domain.Tag {
	return slices.Concat(command.RevisionTags(), command.ReferenceTags())
}

// Load と同じく、コマンドが読むタグのどれかを持つイベントだけを返す
func load[S any](command domain.Command[S], history ...domain.Event) []domain.RecordedEvent {
	tags := readTags(command)
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if slices.ContainsFunc(recorded.Event.WriteTags(), func(tag domain.Tag) bool { return slices.Contains(tags, tag) }) {
			events = append(events, recorded)
		}
	}
	return events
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

func registerCommand(id operator.ID, address operator.Email) operator.RegisterCommand {
	return operator.RegisterCommand{OperatorID: id, PublicID: uuid.New(), Email: address}
}

func register(t *testing.T, id operator.ID, address operator.Email, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, registerCommand(id, address), history...)
}

func link(t *testing.T, acc operator.Account, address operator.Email, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, operator.LinkAccountCommand{Account: acc, Email: address}, history...)
}
