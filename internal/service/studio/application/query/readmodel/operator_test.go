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
	secondEmail := mustEmail(t, "second@example.com")
	issuer, err := operator.NewIssuer("https://studio.example.com")
	require.NoError(t, err)
	subject, err := operator.NewSubject("subject-1")
	require.NoError(t, err)
	events := []domain.Event{
		&operator.OperatorRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), OperatorID: operatorID, PublicID: publicID},
		&operator.OperatorEmailRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), Email: firstEmail, OperatorID: operatorID},
		&operator.OperatorAccountLinkedEvent{
			EventMeta: domain.NewEventMeta(registeredAt.Add(time.Hour)),
			Email:     firstEmail, Issuer: issuer, Subject: subject, OperatorID: operatorID,
		},
		&operator.OperatorEmailRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt.Add(2 * time.Hour)), Email: secondEmail, OperatorID: operatorID},
	}

	var state readmodel.Operator
	for _, event := range events {
		state = state.Evolve(event)
	}

	updatedAt := registeredAt.Add(2 * time.Hour)
	metadata := readmodel.OperatorMetadata{
		RegisteredAt: registeredAt,
		UpdatedAt:    updatedAt,
		Emails: []readmodel.OperatorEmail{
			{Email: "second@example.com", RegisteredAt: updatedAt},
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

func TestOperator_EvolveRegisteredStartsWithEmptyLists(t *testing.T) {
	registeredAt := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)

	state := readmodel.Operator{}.Evolve(&operator.OperatorRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), OperatorID: mustOperatorID(t, 1), PublicID: uuid.New(),
	})

	// 空の配列は null でなく [] で書く（読む側が null を区別しなくて済むように）
	require.NotNil(t, state.Metadata.Emails)
	require.NotNil(t, state.Metadata.Subjects)
	require.Empty(t, state.Metadata.Emails)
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
