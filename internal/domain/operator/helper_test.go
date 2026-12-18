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
	linkedAt     = registeredAt.Add(time.Hour)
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
	issuer, err := operator.NewIssuer("https://issuer.example.com")
	require.NoError(t, err)
	subject, err := operator.NewSubject(subjectValue)
	require.NoError(t, err)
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

// Load と同じく、境界のタグのどれかを持つイベントだけを返す
func load[S any](b domain.Boundary[S], history ...domain.Event) []domain.RecordedEvent {
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if slices.ContainsFunc(recorded.Event.WriteTags(), func(tag domain.Tag) bool { return slices.Contains(b.Tags(), tag) }) {
			events = append(events, recorded)
		}
	}
	return events
}

// 境界を読んで状態を作る
func evolve[S any](t *testing.T, b domain.Boundary[S], history ...domain.Event) S {
	t.Helper()
	state, err := b.Evolve(load(b, history...))
	require.NoError(t, err)
	return state
}

func register(t *testing.T, id operator.ID, address operator.Email, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := operator.DecideOperatorRegister(
		evolve(t, operator.OperatorRegisterBoundary(id, address), history...),
		operator.OperatorRegisterCommand{OperatorID: id, PublicID: uuid.New(), Email: address},
		registeredAt,
	)
	require.NoError(t, err)
	return events
}

func link(t *testing.T, acc operator.Account, address operator.Email, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := operator.DecideOperatorAccountLink(
		evolve(t, operator.OperatorAccountLinkBoundary(acc, address), history...),
		operator.OperatorAccountLinkCommand{Account: acc, Email: address},
		linkedAt,
	)
	require.NoError(t, err)
	return events
}
