package npcavatar_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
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
	id         npcavatar.ID
	operatorID operator.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: npcavatartest.ID(t, 50), operatorID: operatorID}
}

// 同じオペレーターで操作する、ほかの ID の NPC のアバター
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	f.id = npcavatartest.ID(t, value)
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

// 登録した後の記録（名前も持つ登録のイベント）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.registerCommand(t, name), history...)
}

func (f fixture) registerCommand(t *testing.T, name string) npcavatar.RegisterCommand {
	t.Helper()
	return npcavatar.RegisterCommand{
		NPCAvatarID: f.id, PublicID: publicID, Name: npcavatartest.Name(t, name), RegisteredByOperatorID: f.operatorID,
	}
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "ゴリガン")
}

// 使用可で公開できる記録（公開済みのデッキ 1・2 と思考パターン 1 を割り当てた。最後のイベントは思考パターンの割り当て）
func (f fixture) publishable(t *testing.T) []domain.Event {
	t.Helper()
	history := then(f.draft(t), publishedDecks(t, 1, 2))
	history = then(history, publishedMindsets(t, 1))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1, 2), history...))
	return then(history, f.setMindsets(t, f.setMindsetsCommand(t, 1), history...))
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

// publishable の割り当てを、呼ぶ側が先に読んだものとして渡す
func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.publishCommand(t, []int64{1, 2}, []int64{1}), history...)
}

// deckValues・mindsetValues は、呼ぶ側が先に読んだ、割り当てているデッキ・思考パターン
func (f fixture) publishCommand(t *testing.T, deckValues, mindsetValues []int64) npcavatar.PublishCommand {
	t.Helper()
	return npcavatar.PublishCommand{
		NPCAvatarID:           f.id,
		NPCDeckIDs:            deckIDs(t, deckValues...),
		NPCMindsetIDs:         mindsetIDs(t, mindsetValues...),
		PublishedByOperatorID: f.operatorID,
	}
}

func (f fixture) changeAvailability(t *testing.T, availability master.Availability, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.changeAvailabilityCommand(availability), history...)
}

func (f fixture) changeAvailabilityCommand(availability master.Availability) npcavatar.ChangeAvailabilityCommand {
	return npcavatar.ChangeAvailabilityCommand{
		NPCAvatarID: f.id, Availability: availability, ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.deleteCommand(), history...)
}

func (f fixture) deleteCommand() npcavatar.DeleteCommand {
	return npcavatar.DeleteCommand{NPCAvatarID: f.id, DeletedByOperatorID: f.operatorID}
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.renameCommand(t, name), history...)
}

func (f fixture) renameCommand(t *testing.T, name string) npcavatar.RenameCommand {
	t.Helper()
	return npcavatar.RenameCommand{
		NPCAvatarID: f.id, Name: npcavatartest.Name(t, name), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) availability(t *testing.T, history ...domain.Event) master.Availability {
	t.Helper()
	availability, err := npcavatar.EvolveAvailability(f.id, recordedEvents(history...))
	require.NoError(t, err)
	return availability
}

func (f fixture) setDecksCommand(t *testing.T, values ...int64) npcavatar.SetDecksCommand {
	t.Helper()
	return npcavatar.SetDecksCommand{NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, values...), ChangedByOperatorID: f.operatorID}
}

func (f fixture) setMindsetsCommand(t *testing.T, values ...int64) npcavatar.SetMindsetsCommand {
	t.Helper()
	return npcavatar.SetMindsetsCommand{
		NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, values...), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) setDecks(t *testing.T, command npcavatar.SetDecksCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}

func (f fixture) setMindsets(
	t *testing.T, command npcavatar.SetMindsetsCommand, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}

func (f fixture) decks(t *testing.T, history ...domain.Event) []npcdeck.ID {
	t.Helper()
	return evolve(t, f.setDecksCommand(t), history...).NPCDeckIDs
}

func (f fixture) mindsets(t *testing.T, history ...domain.Event) []npcmindset.ID {
	t.Helper()
	return evolve(t, f.setMindsetsCommand(t), history...).NPCMindsetIDs
}

func deckIDs(t *testing.T, values ...int64) []npcdeck.ID {
	t.Helper()
	ids := make([]npcdeck.ID, len(values))
	for i, value := range values {
		ids[i] = npcdecktest.ID(t, value)
	}
	return ids
}

func mindsetIDs(t *testing.T, values ...int64) []npcmindset.ID {
	t.Helper()
	ids := make([]npcmindset.ID, len(values))
	for i, value := range values {
		ids[i] = npcmindsettest.ID(t, value)
	}
	return ids
}

// NPC のデッキの記録（登録・公開・使用可否・削除）。NPC のアバターの判断はライフサイクルと使用可否と公開のタグを読む
func registeredDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcdeck.RegisteredEvent{NPCDeckID: npcdecktest.ID(t, value)})
	}
	return events
}

func publishedDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredDecks(t, values...)
	for _, value := range values {
		events = append(events, &npcdeck.PublishedEvent{NPCDeckID: npcdecktest.ID(t, value)})
	}
	return events
}

func unavailableDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcdeck.AvailabilityChangedEvent{
			NPCDeckID: npcdecktest.ID(t, value), Availability: master.AvailabilityUnavailable,
		})
	}
	return events
}

func availableDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcdeck.AvailabilityChangedEvent{
			NPCDeckID: npcdecktest.ID(t, value), Availability: master.AvailabilityAvailable,
		})
	}
	return events
}

func deletedDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcdeck.DeletedEvent{NPCDeckID: npcdecktest.ID(t, value), Name: npcdecktest.Name(t, "削除したデッキ")})
	}
	return events
}

func registeredMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcmindset.RegisteredEvent{NPCMindsetID: npcmindsettest.ID(t, value)})
	}
	return events
}

func publishedMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredMindsets(t, values...)
	for _, value := range values {
		events = append(events, &npcmindset.PublishedEvent{NPCMindsetID: npcmindsettest.ID(t, value)})
	}
	return events
}

func unavailableMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcmindset.AvailabilityChangedEvent{
			NPCMindsetID: npcmindsettest.ID(t, value), Availability: master.AvailabilityUnavailable,
		})
	}
	return events
}

func availableMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcmindset.AvailabilityChangedEvent{
			NPCMindsetID: npcmindsettest.ID(t, value), Availability: master.AvailabilityAvailable,
		})
	}
	return events
}

func deletedMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcmindset.DeletedEvent{
			NPCMindsetID: npcmindsettest.ID(t, value), Name: npcmindsettest.Name(t, "削除した思考パターン"),
		})
	}
	return events
}
