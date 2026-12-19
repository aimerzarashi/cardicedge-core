package npcmindset_test

import (
	"encoding/json/v2"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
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

// Load と同じく、コマンドが読むタグのどれかを持つイベントだけを返す
func load[S any](command domain.Command[S], history ...domain.Event) []domain.RecordedEvent {
	readTags := slices.Concat(command.RevisionTags(), command.ReferenceTags())
	var events []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if slices.ContainsFunc(recorded.Event.WriteTags(), func(tag domain.Tag) bool { return slices.Contains(readTags, tag) }) {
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

func then(history []domain.Event, events []domain.Event) []domain.Event {
	return append(slices.Clone(history), events...)
}

// 登録した後の記録（名前も持つ登録のイベント 1 つ）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.registerCommand(t, name), history...)
}

func (f fixture) registerCommand(t *testing.T, name string) npcmindset.RegisterCommand {
	t.Helper()
	return npcmindset.RegisterCommand{
		NPCMindsetID: f.id, PublicID: publicID, Name: npcmindsettest.Name(t, name), RegisteredByOperatorID: f.operatorID,
	}
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "バランス")
}

// 登録の直後と違う重み（公開の中身が、登録の値でなく変えた後の値であることを確かめるため）にした記録
func (f fixture) publishable(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	history = then(history, f.setActionWeights(t, aggressiveActionWeights(t), history...))
	return then(history, f.setCriterionWeights(t, aggressiveCriterionWeights(t), history...))
}

func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.publishable(t)
	return then(history, f.publish(t, history...))
}

// 削除した後の記録
func (f fixture) deleted(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.delete(t, history...))
}

func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.publishCommand(), history...)
}

func (f fixture) publishCommand() npcmindset.PublishCommand {
	return npcmindset.PublishCommand{NPCMindsetID: f.id, PublishedByOperatorID: f.operatorID}
}

// 公開のイベントの期待値。重みは変えた後の値を渡す
func (f fixture) snapshot(
	t *testing.T, availability master.Availability, actionWeights npcmindset.ActionWeights, criterionWeights npcmindset.CriterionWeights,
) *npcmindset.PublishedEvent {
	t.Helper()
	return &npcmindset.PublishedEvent{
		EventMeta:             domain.NewEventMeta(changedAt),
		NPCMindsetID:          f.id,
		Name:                  npcmindsettest.Name(t, "バランス"),
		Availability:          availability,
		ActionWeights:         actionWeights,
		CriterionWeights:      criterionWeights,
		PublishedByOperatorID: f.operatorID,
	}
}

func (f fixture) changeAvailability(t *testing.T, availability master.Availability, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.changeAvailabilityCommand(availability), history...)
}

func (f fixture) changeAvailabilityCommand(availability master.Availability) npcmindset.ChangeAvailabilityCommand {
	return npcmindset.ChangeAvailabilityCommand{
		NPCMindsetID: f.id, Availability: availability, ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) availability(t *testing.T, history ...domain.Event) master.Availability {
	t.Helper()
	return evolve(t, f.changeAvailabilityCommand(master.AvailabilityAvailable), history...).Availability
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.deleteCommand(), history...)
}

func (f fixture) deleteCommand() npcmindset.DeleteCommand {
	return npcmindset.DeleteCommand{NPCMindsetID: f.id, DeletedByOperatorID: f.operatorID}
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.renameCommand(t, name), history...)
}

func (f fixture) renameCommand(t *testing.T, name string) npcmindset.RenameCommand {
	t.Helper()
	return npcmindset.RenameCommand{
		NPCMindsetID: f.id, Name: npcmindsettest.Name(t, name), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) setActionWeights(
	t *testing.T, weights npcmindset.ActionWeights, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, f.setActionWeightsCommand(weights), history...)
}

func (f fixture) setActionWeightsCommand(weights npcmindset.ActionWeights) npcmindset.SetActionWeightsCommand {
	return npcmindset.SetActionWeightsCommand{
		NPCMindsetID: f.id, ActionWeights: weights, ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) setCriterionWeights(
	t *testing.T, weights npcmindset.CriterionWeights, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, f.setCriterionWeightsCommand(weights), history...)
}

func (f fixture) setCriterionWeightsCommand(
	weights npcmindset.CriterionWeights,
) npcmindset.SetCriterionWeightsCommand {
	return npcmindset.SetCriterionWeightsCommand{
		NPCMindsetID: f.id, CriterionWeights: weights, ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) actionWeights(t *testing.T, history ...domain.Event) npcmindset.ActionWeights {
	t.Helper()
	return evolve(t, f.setActionWeightsCommand(nil), history...).ActionWeights
}

func (f fixture) criterionWeights(t *testing.T, history ...domain.Event) npcmindset.CriterionWeights {
	t.Helper()
	return evolve(t, f.setCriterionWeightsCommand(nil), history...).CriterionWeights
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
