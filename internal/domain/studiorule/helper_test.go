package studiorule_test

import (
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
	studioRuleID, err := studiorule.NewID(7)
	require.NoError(t, err)
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: studioRuleID, operatorID: operatorID}
}

func (f fixture) registerEvent(t *testing.T) domain.Event {
	t.Helper()
	events, err := studiorule.DecideStudioRuleRegister(studiorule.StudioRuleInitialState(f.id), studiorule.StudioRuleRegisterCommand{PublicID: publicID}, registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events[0]
}

// 登録のイベントを位置 1 から保存したものとして、ボードの spec の境界で読む
func (f fixture) boardSpec(t *testing.T) studiorule.StudioRuleState {
	t.Helper()
	state, err := studiorule.EvolveStudioRuleBoardSpec(studiorule.StudioRuleBoardSpecInitialState(f.id), recordedEvents(1, f.registerEvent(t)))
	require.NoError(t, err)
	return state
}

func boardSpecOf(t *testing.T, minSize, maxSize int) studiorule.BoardSpec {
	t.Helper()
	minValue, err := board.NewMinSize(minSize)
	require.NoError(t, err)
	maxValue, err := board.NewMaxSize(maxSize)
	require.NoError(t, err)
	sizeRange, err := board.NewSizeRange(minValue, maxValue)
	require.NoError(t, err)
	return studiorule.BoardSpec{Size: sizeRange}
}

func (f fixture) changeBoardSpecEvent(t *testing.T, spec studiorule.BoardSpec) domain.Event {
	t.Helper()
	events, err := studiorule.DecideStudioRuleChangeBoardSpec(f.boardSpec(t), studiorule.StudioRuleChangeBoardSpecCommand{Spec: spec, ChangedByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events[0]
}

// ストアの Save と同じく、タグごとに 1 から版を振って記録する。位置は firstPosition から 1 つずつ振る
func recordedEvents(firstPosition int64, events ...domain.Event) []domain.RecordedEvent {
	last := domain.NewVersions()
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
