package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

func TestOperator_EvolveKeepsEmailsAndSubjectsNewestFirst(t *testing.T) {
	operatorID := mustOperatorID(t, 1)
	publicID := uuid.New()
	registeredAt := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	firstEmail := mustEmail(t, "first@example.com")
	issuer, err := operator.NewIssuer("https://studio.example.com")
	require.NoError(t, err)
	subject, err := operator.NewSubject("subject-1")
	require.NoError(t, err)
	events := []domain.Event{
		&operator.RegisteredEvent{
			EventMeta: domain.NewEventMeta(registeredAt), OperatorID: operatorID, PublicID: publicID, Email: firstEmail,
		},
		&operator.AccountLinkedEvent{
			EventMeta: domain.NewEventMeta(registeredAt.Add(time.Hour)),
			Email:     firstEmail, Issuer: issuer, Subject: subject, OperatorID: operatorID,
		},
	}

	var state readmodel.Operator
	for _, event := range events {
		state = state.Evolve(event)
	}

	updatedAt := registeredAt.Add(time.Hour)
	metadata := readmodel.OperatorMetadata{
		RegisteredAt: registeredAt,
		UpdatedAt:    updatedAt,
		Emails: []readmodel.OperatorEmail{
			{Email: "first@example.com", RegisteredAt: registeredAt},
		},
		Subjects: []readmodel.OperatorSubject{
			{Email: "first@example.com", Issuer: "https://studio.example.com", Subject: "subject-1", LinkedAt: registeredAt.Add(time.Hour)},
		},
	}
	require.Equal(t, readmodel.Operator{
		OperatorID:   publicID,
		RegisteredAt: registeredAt,
		UpdatedAt:    updatedAt,
		Metadata:     metadata,
	}, state)
}

func TestOperator_EvolveRegisteredStartsWithTheEmailAndEmptySubjects(t *testing.T) {
	registeredAt := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	state := readmodel.Operator{}.Evolve(&operator.RegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), OperatorID: mustOperatorID(t, 1), PublicID: uuid.New(),
		Email: mustEmail(t, "first@example.com"),
	})

	// 空の配列は null でなく [] で書く（読む側が null を区別しなくて済むように）
	require.Equal(t, []readmodel.OperatorEmail{{Email: "first@example.com", RegisteredAt: registeredAt}}, state.Metadata.Emails)
	require.NotNil(t, state.Metadata.Subjects)
	require.Empty(t, state.Metadata.Subjects)
}

func mustOperatorID(t *testing.T, value int64) operator.ID {
	t.Helper()
	id, err := operator.NewID(value)
	require.NoError(t, err)
	return id
}

func mustEmail(t *testing.T, value string) operator.Email {
	t.Helper()
	email, err := operator.NewEmail(value)
	require.NoError(t, err)
	return email
}
