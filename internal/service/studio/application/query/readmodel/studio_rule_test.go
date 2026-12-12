package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 当て方は GameRule.Evolve と同じ
func TestStudioRule_EvolveKeepsSpecNameAndRevision(t *testing.T) {
	studioRuleID, err := studiorule.NewID(1)
	require.NoError(t, err)
	operatorID, err := operator.NewID(2)
	require.NoError(t, err)
	name, err := studiorule.NewName("Ｓｔａｎｄａｒｄ")
	require.NoError(t, err)
	minSize, err := board.NewMinSize(4)
	require.NoError(t, err)
	maxSize, err := board.NewMaxSize(16)
	require.NoError(t, err)
	sizeRange, err := board.NewSizeRange(minSize, maxSize)
	require.NoError(t, err)
	boardSpec := studiorule.BoardSpec{Size: sizeRange}
	publicID := uuid.New()
	registeredAt := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	changedAt := registeredAt.Add(time.Minute)
	events := []struct {
		position int64
		event    domain.Event
	}{
		{1, &studiorule.StudioRuleRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), StudioRuleID: studioRuleID, PublicID: publicID, BoardSpec: studiorule.DefaultBoardSpec()}},
		{2, &studiorule.StudioRuleNameRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), Name: name, StudioRuleID: studioRuleID}},
		{7, &studiorule.StudioRuleBoardSpecChangedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StudioRuleID: studioRuleID, BoardSpec: boardSpec, ChangedByOperatorID: operatorID,
		}},
	}

	var state readmodel.StudioRule
	for _, e := range events {
		state = state.Evolve(e.position, e.event)
	}

	board := readmodel.StudioRuleBoardSpecMetadata{MinSize: 4, MaxSize: 16}
	metadata := readmodel.StudioRuleMetadata{RegisteredAt: registeredAt, UpdatedAt: changedAt, Name: "Ｓｔａｎｄａｒｄ", Revision: 7, BoardSpec: board}
	require.Equal(t, readmodel.StudioRule{
		StudioRuleID:   publicID,
		NormalizedName: "standard",
		RegisteredAt:   registeredAt,
		UpdatedAt:      changedAt,
		Metadata:       metadata,
	}, state)
}
