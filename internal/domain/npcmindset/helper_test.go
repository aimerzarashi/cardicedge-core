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

type decideFunc[C any] func(npcmindset.NPCMindsetState, C, time.Time) ([]domain.Event, error)

// Decide して、出たイベントを 1 回の保存として当てる。変わらない操作ではイベントが無く、状態もそのまま
func apply[C any](t *testing.T, state npcmindset.NPCMindsetState, decide decideFunc[C], cmd C) (npcmindset.NPCMindsetState, []domain.Event) {
	t.Helper()
	events, err := decide(state, cmd, changedAt)
	require.NoError(t, err)
	if len(events) == 0 {
		return state, events
	}
	return saved(t, state, events), events
}

// 保存したものとして、状態と同じ境界で当てる。位置は今の位置の次から振る
func saved(t *testing.T, state npcmindset.NPCMindsetState, events []domain.Event) npcmindset.NPCMindsetState {
	t.Helper()
	var evolve func(npcmindset.NPCMindsetState, []domain.RecordedEvent) (npcmindset.NPCMindsetState, error)
	var position int64
	switch s := state.(type) {
	case npcmindset.NPCMindsetActionWeights:
		evolve, position = npcmindset.EvolveNPCMindsetActionWeights, s.Position
	case npcmindset.NPCMindsetCriterionWeights:
		evolve, position = npcmindset.EvolveNPCMindsetCriterionWeights, s.Position
	case npcmindset.NPCMindsetLifecycle:
		evolve, position = npcmindset.EvolveNPCMindsetLifecycle, s.Position
	default:
		require.FailNow(t, "saved needs a registered state")
	}
	next, err := evolve(state, recordedEvents(state.GetVersions(), position+1, events...))
	require.NoError(t, err)
	return next
}

// ストアの Save と同じく、タグごとに読んだ最後の版（無ければ 0）から 1 つずつ版を振って記録する。位置は firstPosition から 1 つずつ振る
func recordedEvents(versions domain.Versions, firstPosition int64, events ...domain.Event) []domain.RecordedEvent {
	last := domain.NewVersions()
	for tag, version := range versions {
		last[tag] = version
	}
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

func (f fixture) registerEvents(t *testing.T) []domain.Event {
	t.Helper()
	events, err := npcmindset.DecideNPCMindsetRegister(
		npcmindset.NPCMindsetInitialState(f.id), npcmindset.NPCMindsetRegisterCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt,
	)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events
}

// 登録のイベントを位置 1 から保存したものとして、行動の種類ごとの重みの境界で読む
func (f fixture) actionWeightsBoundary(t *testing.T) npcmindset.NPCMindsetState {
	t.Helper()
	state, err := npcmindset.EvolveNPCMindsetActionWeights(npcmindset.NPCMindsetActionWeightsInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、採点基準ごとの重みの境界で読む
func (f fixture) criterionWeightsBoundary(t *testing.T) npcmindset.NPCMindsetState {
	t.Helper()
	state, err := npcmindset.EvolveNPCMindsetCriterionWeights(npcmindset.NPCMindsetCriterionWeightsInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、ライフサイクルの状態の境界で読む（準備中）
func (f fixture) draftLifecycle(t *testing.T) npcmindset.NPCMindsetState {
	t.Helper()
	state, err := npcmindset.EvolveNPCMindsetLifecycle(npcmindset.NPCMindsetLifecycleInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

func (f fixture) publishedLifecycle(t *testing.T) npcmindset.NPCMindsetState {
	t.Helper()
	next, events := apply(t, f.draftLifecycle(t), npcmindset.DecideNPCMindsetPublish, npcmindset.NPCMindsetPublishCommand{PublishedByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) retiredLifecycle(t *testing.T) npcmindset.NPCMindsetState {
	t.Helper()
	next, events := apply(t, f.publishedLifecycle(t), npcmindset.DecideNPCMindsetRetire, npcmindset.NPCMindsetRetireCommand{RetiredByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) setActionWeightsCommand(weights npcmindset.ActionWeights) npcmindset.NPCMindsetSetActionWeightsCommand {
	return npcmindset.NPCMindsetSetActionWeightsCommand{ActionWeights: weights, ChangedByOperatorID: f.operatorID}
}

func (f fixture) setCriterionWeightsCommand(weights npcmindset.CriterionWeights) npcmindset.NPCMindsetSetCriterionWeightsCommand {
	return npcmindset.NPCMindsetSetCriterionWeightsCommand{CriterionWeights: weights, ChangedByOperatorID: f.operatorID}
}

// 削除した思考パターンを、行動の種類ごとの重みの境界で読んだ状態
func (f fixture) deletedActionWeights(t *testing.T) npcmindset.NPCMindsetState {
	t.Helper()
	actionWeights := f.actionWeightsBoundary(t)
	events, err := npcmindset.DecideNPCMindsetDelete(
		actionWeights, f.criterionWeightsBoundary(t), f.draftLifecycle(t), ownerState(t, f.id, registerName(t, f.id, "消す思考パターン")...), npcmindset.NPCMindsetDeleteCommand{}, changedAt,
	)
	require.NoError(t, err)
	return saved(t, actionWeights, events)
}

func actionWeightsOf(t *testing.T, state npcmindset.NPCMindsetState) npcmindset.ActionWeights {
	t.Helper()
	s, ok := state.(npcmindset.NPCMindsetActionWeights)
	require.True(t, ok)
	return s.ActionWeights
}

func criterionWeightsOf(t *testing.T, state npcmindset.NPCMindsetState) npcmindset.CriterionWeights {
	t.Helper()
	s, ok := state.(npcmindset.NPCMindsetCriterionWeights)
	require.True(t, ok)
	return s.CriterionWeights
}

func statusOf(t *testing.T, state npcmindset.NPCMindsetState) npcmindset.Status {
	t.Helper()
	s, ok := state.(npcmindset.NPCMindsetLifecycle)
	require.True(t, ok)
	return s.Status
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

func registerName(t *testing.T, npcMindsetID npcmindset.ID, name string) []domain.Event {
	t.Helper()
	events, err := npcmindset.DecideNPCMindsetNameRegister(npcmindset.NPCMindsetNameState{}, npcmindset.NPCMindsetNameRegisterCommand{NPCMindsetID: npcMindsetID, Name: npcmindsettest.Name(t, name)}, registeredAt)
	require.NoError(t, err)
	return events
}

// history の後に、npcMindsetID の名前を name に変える
func renameName(t *testing.T, npcMindsetID npcmindset.ID, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := npcmindset.DecideNPCMindsetNameChange(nameState(t, npcMindsetID, name, history...), npcmindset.NPCMindsetNameChangeCommand{NPCMindsetID: npcMindsetID, Name: npcmindsettest.Name(t, name)}, changedAt)
	require.NoError(t, err)
	return events
}

// history を位置 1 から 1 回ずつ保存したものとして、Load と同じく読んだタグを持つイベントだけを返す
func loaded(history []domain.Event, read ...domain.Tag) []domain.RecordedEvent {
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(domain.Versions{}, 1, history...) {
		if slices.ContainsFunc(recorded.Event.Tags(), func(tag domain.Tag) bool { return slices.Contains(read, tag) }) {
			events = append(events, recorded)
		}
	}
	return events
}

// npcMindsetID の思考パターンと name の名前のタグで読んだ名簿
func nameState(t *testing.T, npcMindsetID npcmindset.ID, name string, history ...domain.Event) npcmindset.NPCMindsetNameState {
	t.Helper()
	read := []domain.Tag{npcmindset.NPCMindsetNameOwnerTag(npcMindsetID), npcmindset.NPCMindsetNameTag(npcmindsettest.Name(t, name))}
	state, err := npcmindset.EvolveNPCMindsetName(npcMindsetID, npcmindsettest.Name(t, name), loaded(history, read...))
	require.NoError(t, err)
	return state
}

// npcMindsetID の思考パターンの持ち主のタグだけで読んだ名簿（削除のとき）
func ownerState(t *testing.T, npcMindsetID npcmindset.ID, history ...domain.Event) npcmindset.NPCMindsetNameState {
	t.Helper()
	state, err := npcmindset.EvolveNPCMindsetNameOwner(npcMindsetID, loaded(history, npcmindset.NPCMindsetNameOwnerTag(npcMindsetID)))
	require.NoError(t, err)
	return state
}
