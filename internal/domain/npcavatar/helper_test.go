package npcavatar_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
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
func decide[S, C any](
	t *testing.T, b domain.Boundary[S], decideFunc func(S, C, time.Time) ([]domain.Event, error), cmd C, history ...domain.Event,
) []domain.Event {
	t.Helper()
	events, err := decideFunc(evolve(t, b, history...), cmd, changedAt)
	require.NoError(t, err)
	return events
}

func then(history []domain.Event, events []domain.Event) []domain.Event {
	return append(slices.Clone(history), events...)
}

// 登録した後の記録（登録と名前の登録の 2 つのイベント）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	avatarName := npcavatartest.Name(t, name)
	return decide(t, npcavatar.NPCAvatarRegisterBoundary(f.id, avatarName), npcavatar.DecideNPCAvatarRegister, npcavatar.NPCAvatarRegisterCommand{
		NPCAvatarID: f.id, PublicID: publicID, Name: avatarName, RegisteredByOperatorID: f.operatorID,
	}, history...)
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "ゴリガン")
}

func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.publish(t, history...))
}

func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	cmd := npcavatar.NPCAvatarPublishCommand{NPCAvatarID: f.id, PublishedByOperatorID: f.operatorID}
	return decide(t, npcavatar.NPCAvatarPublishBoundary(f.id), npcavatar.DecideNPCAvatarPublish, cmd, history...)
}

func (f fixture) retire(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	cmd := npcavatar.NPCAvatarRetireCommand{NPCAvatarID: f.id, RetiredByOperatorID: f.operatorID}
	return decide(t, npcavatar.NPCAvatarRetireBoundary(f.id), npcavatar.DecideNPCAvatarRetire, cmd, history...)
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	cmd := npcavatar.NPCAvatarDeleteCommand{NPCAvatarID: f.id, DeletedByOperatorID: f.operatorID}
	return decide(t, npcavatar.NPCAvatarDeleteBoundary(f.id), npcavatar.DecideNPCAvatarDelete, cmd, history...)
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	avatarName := npcavatartest.Name(t, name)
	cmd := npcavatar.NPCAvatarRenameCommand{NPCAvatarID: f.id, Name: avatarName, ChangedByOperatorID: f.operatorID}
	return decide(t, npcavatar.NPCAvatarRenameBoundary(f.id, avatarName), npcavatar.DecideNPCAvatarRename, cmd, history...)
}

func (f fixture) status(t *testing.T, history ...domain.Event) npcavatar.Status {
	t.Helper()
	return evolve(t, npcavatar.NPCAvatarPublishBoundary(f.id), history...).Status
}

func (f fixture) setDecksCommand(t *testing.T, values ...int64) npcavatar.NPCAvatarSetDecksCommand {
	t.Helper()
	return npcavatar.NPCAvatarSetDecksCommand{NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, values...), ChangedByOperatorID: f.operatorID}
}

func (f fixture) setMindsetsCommand(t *testing.T, values ...int64) npcavatar.NPCAvatarSetMindsetsCommand {
	t.Helper()
	return npcavatar.NPCAvatarSetMindsetsCommand{NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, values...), ChangedByOperatorID: f.operatorID}
}

// コマンドを動かす側と同じく、割り当てるデッキを読むタグにした境界
func (f fixture) setDecksBoundary(cmd npcavatar.NPCAvatarSetDecksCommand) domain.Boundary[npcavatar.NPCAvatarSetDecksState] {
	return npcavatar.NPCAvatarSetDecksBoundary(f.id, cmd.NPCDeckIDs)
}

func (f fixture) setMindsetsBoundary(cmd npcavatar.NPCAvatarSetMindsetsCommand) domain.Boundary[npcavatar.NPCAvatarSetMindsetsState] {
	return npcavatar.NPCAvatarSetMindsetsBoundary(f.id, cmd.NPCMindsetIDs)
}

func (f fixture) setDecks(t *testing.T, cmd npcavatar.NPCAvatarSetDecksCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.setDecksBoundary(cmd), npcavatar.DecideNPCAvatarSetDecks, cmd, history...)
}

func (f fixture) setMindsets(t *testing.T, cmd npcavatar.NPCAvatarSetMindsetsCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.setMindsetsBoundary(cmd), npcavatar.DecideNPCAvatarSetMindsets, cmd, history...)
}

func (f fixture) decks(t *testing.T, history ...domain.Event) []npcdeck.ID {
	t.Helper()
	return evolve(t, npcavatar.NPCAvatarSetDecksBoundary(f.id, nil), history...).NPCDeckIDs
}

func (f fixture) mindsets(t *testing.T, history ...domain.Event) []npcmindset.ID {
	t.Helper()
	return evolve(t, npcavatar.NPCAvatarSetMindsetsBoundary(f.id, nil), history...).NPCMindsetIDs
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

// NPC のデッキの記録（ライフサイクルのタグに書く登録と公開・使用不可・削除）。NPC のアバターの判断はライフサイクルの状態だけを読む
func registeredDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcdeck.NPCDeckRegisteredEvent{NPCDeckID: npcdecktest.ID(t, value)})
	}
	return events
}

func publishedDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredDecks(t, values...)
	for _, value := range values {
		events = append(events, &npcdeck.NPCDeckPublishedEvent{NPCDeckID: npcdecktest.ID(t, value)})
	}
	return events
}

func retiredDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcdeck.NPCDeckRetiredEvent{NPCDeckID: npcdecktest.ID(t, value)})
	}
	return events
}

func deletedDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcdeck.NPCDeckDeletedEvent{NPCDeckID: npcdecktest.ID(t, value), Name: npcdecktest.Name(t, "削除したデッキ")})
	}
	return events
}

func registeredMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcmindset.NPCMindsetRegisteredEvent{NPCMindsetID: npcmindsettest.ID(t, value)})
	}
	return events
}

func publishedMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredMindsets(t, values...)
	for _, value := range values {
		events = append(events, &npcmindset.NPCMindsetPublishedEvent{NPCMindsetID: npcmindsettest.ID(t, value)})
	}
	return events
}

func retiredMindsets(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcmindset.NPCMindsetRetiredEvent{NPCMindsetID: npcmindsettest.ID(t, value)})
	}
	return events
}
