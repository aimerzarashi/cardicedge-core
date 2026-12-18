package npcmindset_test

import (
	"encoding/json/v2"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredAt = time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         npcmindset.ID
	operatorID operator.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: npcmindsettest.ID(t, 40), operatorID: operatorID}
}

// 同じオペレーターで操作する、ほかの ID の思考パターン
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	f.id = npcmindsettest.ID(t, value)
	return f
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

func evolve[S any](t *testing.T, b domain.Boundary[S], history ...domain.Event) S {
	t.Helper()
	state, err := b.Evolve(load(b, history...))
	require.NoError(t, err)
	return state
}

// history の後に、境界を読んで判断する（判断の誤りを確かめるテストは、evolve で作った状態を Decide に直接渡す）
func decide[S, C any](t *testing.T, b domain.Boundary[S], decideFunc func(S, C, time.Time) ([]domain.Event, error), cmd C, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := decideFunc(evolve(t, b, history...), cmd, changedAt)
	require.NoError(t, err)
	return events
}

func then(history []domain.Event, events []domain.Event) []domain.Event {
	return append(slices.Clone(history), events...)
}

func (f fixture) registerCommand(name npcmindset.Name) npcmindset.NPCMindsetRegisterCommand {
	return npcmindset.NPCMindsetRegisterCommand{NPCMindsetID: f.id, PublicID: publicID, Name: name, RegisteredByOperatorID: f.operatorID}
}

// 登録した後の記録（登録と名前の登録の 2 つのイベント）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	mindsetName := npcmindsettest.Name(t, name)
	return decide(t, npcmindset.NPCMindsetRegisterBoundary(f.id, mindsetName), npcmindset.DecideNPCMindsetRegister, f.registerCommand(mindsetName), history...)
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "バランス")
}

func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.publish(t, history...))
}

func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(
		t, npcmindset.NPCMindsetPublishBoundary(f.id), npcmindset.DecideNPCMindsetPublish,
		npcmindset.NPCMindsetPublishCommand{NPCMindsetID: f.id, PublishedByOperatorID: f.operatorID}, history...,
	)
}

func (f fixture) retire(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(
		t, npcmindset.NPCMindsetRetireBoundary(f.id), npcmindset.DecideNPCMindsetRetire,
		npcmindset.NPCMindsetRetireCommand{NPCMindsetID: f.id, RetiredByOperatorID: f.operatorID}, history...,
	)
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(
		t, npcmindset.NPCMindsetDeleteBoundary(f.id), npcmindset.DecideNPCMindsetDelete,
		npcmindset.NPCMindsetDeleteCommand{NPCMindsetID: f.id, DeletedByOperatorID: f.operatorID}, history...,
	)
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	mindsetName := npcmindsettest.Name(t, name)
	return decide(
		t, npcmindset.NPCMindsetRenameBoundary(f.id, mindsetName), npcmindset.DecideNPCMindsetRename,
		npcmindset.NPCMindsetRenameCommand{NPCMindsetID: f.id, Name: mindsetName, ChangedByOperatorID: f.operatorID}, history...,
	)
}

func (f fixture) setActionWeights(t *testing.T, weights npcmindset.ActionWeights, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(
		t, npcmindset.NPCMindsetSetActionWeightsBoundary(f.id), npcmindset.DecideNPCMindsetSetActionWeights,
		npcmindset.NPCMindsetSetActionWeightsCommand{NPCMindsetID: f.id, ActionWeights: weights, ChangedByOperatorID: f.operatorID}, history...,
	)
}

func (f fixture) setCriterionWeights(t *testing.T, weights npcmindset.CriterionWeights, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(
		t, npcmindset.NPCMindsetSetCriterionWeightsBoundary(f.id), npcmindset.DecideNPCMindsetSetCriterionWeights,
		npcmindset.NPCMindsetSetCriterionWeightsCommand{NPCMindsetID: f.id, CriterionWeights: weights, ChangedByOperatorID: f.operatorID}, history...,
	)
}

func (f fixture) status(t *testing.T, history ...domain.Event) npcmindset.Status {
	t.Helper()
	return evolve(t, npcmindset.NPCMindsetPublishBoundary(f.id), history...).Status
}

func (f fixture) actionWeights(t *testing.T, history ...domain.Event) npcmindset.ActionWeights {
	t.Helper()
	return evolve(t, npcmindset.NPCMindsetSetActionWeightsBoundary(f.id), history...).ActionWeights
}

func (f fixture) criterionWeights(t *testing.T, history ...domain.Event) npcmindset.CriterionWeights {
	t.Helper()
	return evolve(t, npcmindset.NPCMindsetSetCriterionWeightsBoundary(f.id), history...).CriterionWeights
}

// 重みを変えた、種類のすべてを持つ重み
func aggressiveActionWeights(t *testing.T) npcmindset.ActionWeights {
	t.Helper()
	weights := npcmindset.DefaultActionWeights()
	weights[matchaction.ActionInvadeTerritory] = npcmindsettest.Weight(t, 100)
	weights[matchaction.ActionPayToll] = npcmindsettest.Weight(t, 0)
	return weights
}

func aggressiveCriterionWeights(t *testing.T) npcmindset.CriterionWeights {
	t.Helper()
	weights := npcmindset.DefaultCriterionWeights()
	weights[npcmindset.CriterionOwnTotalMagic] = npcmindsettest.Weight(t, 80)
	return weights
}

// 保存済みのイベントを読み直すときは確かめない（NewAction は知らない種類を作らせない）ので、知らない種類・基準は JSON から読んで作る
func unknownAction(t *testing.T) matchaction.Action {
	t.Helper()
	weights := npcmindsettest.ActionWeights(t, nil)
	require.NoError(t, json.Unmarshal([]byte(`{"unknown":1}`), &weights))
	for action := range weights {
		return action
	}
	require.FailNow(t, "no action")
	return ""
}

func unknownCriterion(t *testing.T) npcmindset.Criterion {
	t.Helper()
	weights := npcmindsettest.CriterionWeights(t, nil)
	require.NoError(t, json.Unmarshal([]byte(`{"unknown":1}`), &weights))
	for criterion := range weights {
		return criterion
	}
	require.FailNow(t, "no criterion")
	return ""
}
