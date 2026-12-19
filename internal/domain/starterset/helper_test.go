package starterset_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

var (
	registeredAt = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         starterset.ID
	operatorID operator.ID
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: startersettest.ID(t, 50), operatorID: operatorID}
}

// 同じオペレーターで操作する、ほかの ID のスターターセット
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	f.id = startersettest.ID(t, value)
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
		isRead := func(tag domain.Tag) bool { return slices.Contains(readTags, tag) }
		if slices.ContainsFunc(recorded.Event.WriteTags(), isRead) {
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

// 履歴がまだ無い（登録していない）スターターセットを指す操作の確かめ用
func noHistory(fixture, *testing.T) []domain.Event {
	return nil
}

// 登録した後の記録（名前も持つ登録のイベント）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.registerCommand(t, name), history...)
}

func (f fixture) registerCommand(t *testing.T, name string) starterset.RegisterCommand {
	t.Helper()
	return starterset.RegisterCommand{
		StarterSetID: f.id, PublicID: publicID, Name: startersettest.Name(t, name), RegisteredByOperatorID: f.operatorID,
	}
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "スターターセット")
}

// 使用可で公開できる記録（公開済みのプリセットデッキ 1・2、ボード 1、NPC のアバター 1 を割り当てた。最後のイベントは NPC のアバターの割り当て）
func (f fixture) publishable(t *testing.T) []domain.Event {
	t.Helper()
	history := then(f.draft(t), publishedPresetDecks(t, 1, 2))
	history = then(history, publishedBoards(t, 1))
	history = then(history, publishedNPCAvatars(t, 1))
	history = then(history, f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1, 2), history...))
	history = then(history, f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), history...))
	return then(history, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), history...))
}

// publishable の割り当てを、呼ぶ側が先に読んだものとして渡す。ほかのスターターセットの記録を history に含めてよい
func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.publishCommand(t, []int64{1, 2}, []int64{1}, []int64{1}), history...)
}

// presetDeckValues・boardValues・npcAvatarValues は、呼ぶ側が先に読んだ、割り当てているもの
func (f fixture) publishCommand(
	t *testing.T, presetDeckValues, boardValues, npcAvatarValues []int64,
) starterset.PublishCommand {
	t.Helper()
	return starterset.PublishCommand{
		StarterSetID:          f.id,
		PresetDeckIDs:         presetDeckIDs(t, presetDeckValues...),
		BoardIDs:              boardIDs(t, boardValues...),
		NPCAvatarIDs:          npcAvatarIDs(t, npcAvatarValues...),
		PublishedByOperatorID: f.operatorID,
	}
}

func (f fixture) changeAvailability(t *testing.T, availability master.Availability, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.changeAvailabilityCommand(availability), history...)
}

func (f fixture) changeAvailabilityCommand(availability master.Availability) starterset.ChangeAvailabilityCommand {
	return starterset.ChangeAvailabilityCommand{
		StarterSetID: f.id, Availability: availability, ChangedByOperatorID: f.operatorID,
	}
}

// 公開した記録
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

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.deleteCommand(), history...)
}

func (f fixture) deleteCommand() starterset.DeleteCommand {
	return starterset.DeleteCommand{StarterSetID: f.id, DeletedByOperatorID: f.operatorID}
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.renameCommand(t, name), history...)
}

func (f fixture) renameCommand(t *testing.T, name string) starterset.RenameCommand {
	t.Helper()
	return starterset.RenameCommand{
		StarterSetID: f.id, Name: startersettest.Name(t, name), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) availability(t *testing.T, history ...domain.Event) master.Availability {
	t.Helper()
	availability, err := starterset.EvolveAvailability(f.id, recordedEvents(history...))
	require.NoError(t, err)
	return availability
}

func (f fixture) setUnlockPresetDecksCommand(t *testing.T, values ...int64) starterset.SetUnlockPresetDecksCommand {
	t.Helper()
	return starterset.SetUnlockPresetDecksCommand{
		StarterSetID: f.id, PresetDeckIDs: presetDeckIDs(t, values...), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) setUnlockBoardsCommand(t *testing.T, values ...int64) starterset.SetUnlockBoardsCommand {
	t.Helper()
	return starterset.SetUnlockBoardsCommand{
		StarterSetID: f.id, BoardIDs: boardIDs(t, values...), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) setUnlockNPCAvatarsCommand(t *testing.T, values ...int64) starterset.SetUnlockNPCAvatarsCommand {
	t.Helper()
	return starterset.SetUnlockNPCAvatarsCommand{
		StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, values...), ChangedByOperatorID: f.operatorID,
	}
}

func (f fixture) setUnlockPresetDecks(
	t *testing.T, command starterset.SetUnlockPresetDecksCommand, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}

func (f fixture) setUnlockBoards(
	t *testing.T, command starterset.SetUnlockBoardsCommand, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}

func (f fixture) setUnlockNPCAvatars(
	t *testing.T, command starterset.SetUnlockNPCAvatarsCommand, history ...domain.Event,
) []domain.Event {
	t.Helper()
	return decide(t, command, history...)
}

func (f fixture) unlockPresetDecks(t *testing.T, history ...domain.Event) []presetdeck.ID {
	t.Helper()
	return evolve(t, f.setUnlockPresetDecksCommand(t), history...).PresetDeckIDs
}

func (f fixture) unlockBoards(t *testing.T, history ...domain.Event) []board.ID {
	t.Helper()
	return evolve(t, f.setUnlockBoardsCommand(t), history...).BoardIDs
}

func (f fixture) unlockNPCAvatars(t *testing.T, history ...domain.Event) []npcavatar.ID {
	t.Helper()
	return evolve(t, f.setUnlockNPCAvatarsCommand(t), history...).NPCAvatarIDs
}

func presetDeckIDs(t *testing.T, values ...int64) []presetdeck.ID {
	t.Helper()
	ids := make([]presetdeck.ID, len(values))
	for i, value := range values {
		ids[i] = presetdecktest.ID(t, value)
	}
	return ids
}

func boardIDs(t *testing.T, values ...int64) []board.ID {
	t.Helper()
	ids := make([]board.ID, len(values))
	for i, value := range values {
		ids[i] = boardtest.ID(t, value)
	}
	return ids
}

func npcAvatarIDs(t *testing.T, values ...int64) []npcavatar.ID {
	t.Helper()
	ids := make([]npcavatar.ID, len(values))
	for i, value := range values {
		ids[i] = npcavatartest.ID(t, value)
	}
	return ids
}

// プリセットデッキの記録（登録・公開・使用可否・削除）。スターターセットの判断はライフサイクルと使用可否と公開のタグを読む
func registeredPresetDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &presetdeck.RegisteredEvent{PresetDeckID: presetdecktest.ID(t, value)})
	}
	return events
}

func publishedPresetDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredPresetDecks(t, values...)
	for _, value := range values {
		events = append(events, &presetdeck.PublishedEvent{PresetDeckID: presetdecktest.ID(t, value)})
	}
	return events
}

func unavailablePresetDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &presetdeck.AvailabilityChangedEvent{
			PresetDeckID: presetdecktest.ID(t, value), Availability: master.AvailabilityUnavailable,
		})
	}
	return events
}

func availablePresetDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &presetdeck.AvailabilityChangedEvent{
			PresetDeckID: presetdecktest.ID(t, value), Availability: master.AvailabilityAvailable,
		})
	}
	return events
}

func deletedPresetDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &presetdeck.DeletedEvent{
			PresetDeckID: presetdecktest.ID(t, value), Name: presetdecktest.Name(t, "削除したデッキ"),
		})
	}
	return events
}

func registeredBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &board.RegisteredEvent{BoardID: boardtest.ID(t, value)})
	}
	return events
}

func publishedBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredBoards(t, values...)
	for _, value := range values {
		events = append(events, &board.PublishedEvent{BoardID: boardtest.ID(t, value)})
	}
	return events
}

func unavailableBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &board.AvailabilityChangedEvent{
			BoardID: boardtest.ID(t, value), Availability: master.AvailabilityUnavailable,
		})
	}
	return events
}

func availableBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &board.AvailabilityChangedEvent{
			BoardID: boardtest.ID(t, value), Availability: master.AvailabilityAvailable,
		})
	}
	return events
}

func registeredNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcavatar.RegisteredEvent{NPCAvatarID: npcavatartest.ID(t, value)})
	}
	return events
}

func publishedNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredNPCAvatars(t, values...)
	for _, value := range values {
		events = append(events, &npcavatar.PublishedEvent{NPCAvatarID: npcavatartest.ID(t, value)})
	}
	return events
}

func unavailableNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcavatar.AvailabilityChangedEvent{
			NPCAvatarID: npcavatartest.ID(t, value), Availability: master.AvailabilityUnavailable,
		})
	}
	return events
}

func availableNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcavatar.AvailabilityChangedEvent{
			NPCAvatarID: npcavatartest.ID(t, value), Availability: master.AvailabilityAvailable,
		})
	}
	return events
}

func deletedNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcavatar.DeletedEvent{
			NPCAvatarID: npcavatartest.ID(t, value), Name: npcavatartest.Name(t, "削除したアバター"),
		})
	}
	return events
}

func deletedBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &board.DeletedEvent{BoardID: boardtest.ID(t, value)})
	}
	return events
}
