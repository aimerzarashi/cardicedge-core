package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

func TestStudioRules_EvolveKeepsRulesAndName(t *testing.T) {
	studioRulesID, err := studiorules.NewID(1)
	require.NoError(t, err)
	name, err := studiorules.NewName("Ｓｔａｎｄａｒｄ")
	require.NoError(t, err)
	publicID := uuid.New()
	registeredAt := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	namedAt := registeredAt.Add(time.Millisecond)
	events := []domain.Event{
		&studiorules.StudioRulesRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), StudioRulesID: studioRulesID, PublicID: publicID, Rules: studiorules.Defaults()},
		&studiorules.StudioRulesNameRegisteredEvent{EventMeta: domain.NewEventMeta(namedAt), Name: name, StudioRulesID: studioRulesID},
	}

	var state readmodel.StudioRules
	for _, event := range events {
		state = state.Evolve(event)
	}

	board := readmodel.StudioRulesBoardMetadata{MinSize: 1, MaxSize: 32}
	rules := readmodel.StudioRulesValuesMetadata{Board: board}
	metadata := readmodel.StudioRulesMetadata{RegisteredAt: registeredAt, UpdatedAt: namedAt, Name: "Ｓｔａｎｄａｒｄ", Rules: rules}
	require.Equal(t, readmodel.StudioRules{
		StudioRulesID:  publicID,
		NormalizedName: "standard",
		RegisteredAt:   registeredAt,
		UpdatedAt:      namedAt,
		Metadata:       metadata,
	}, state)
}
