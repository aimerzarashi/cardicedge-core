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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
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
		for _, tag := range event.Tags() {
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
		if slices.ContainsFunc(recorded.Event.Tags(), func(tag domain.Tag) bool { return slices.Contains(b.Tags(), tag) }) {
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
	setName := startersettest.Name(t, name)
	return decide(t, starterset.StarterSetRegisterBoundary(f.id, setName), starterset.DecideStarterSetRegister, starterset.StarterSetRegisterCommand{
		StarterSetID: f.id, PublicID: publicID, Name: setName, RegisteredByOperatorID: f.operatorID,
	}, history...)
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "スターターセット")
}

// 公開した後の記録。history の後に公開する（公開の枠も読むので、ほかのスターターセットの記録を history に含めてよい）
func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	cmd := starterset.StarterSetPublishCommand{StarterSetID: f.id, PublishedByOperatorID: f.operatorID}
	return decide(t, starterset.StarterSetPublishBoundary(f.id), starterset.DecideStarterSetPublish, cmd, history...)
}

func (f fixture) retire(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	cmd := starterset.StarterSetRetireCommand{StarterSetID: f.id, RetiredByOperatorID: f.operatorID}
	return decide(t, starterset.StarterSetRetireBoundary(f.id), starterset.DecideStarterSetRetire, cmd, history...)
}

// 準備中の登録から公開した記録
func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.publish(t, history...))
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	cmd := starterset.StarterSetDeleteCommand{StarterSetID: f.id, DeletedByOperatorID: f.operatorID}
	return decide(t, starterset.StarterSetDeleteBoundary(f.id), starterset.DecideStarterSetDelete, cmd, history...)
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	setName := startersettest.Name(t, name)
	cmd := starterset.StarterSetRenameCommand{StarterSetID: f.id, Name: setName, ChangedByOperatorID: f.operatorID}
	return decide(t, starterset.StarterSetRenameBoundary(f.id, setName), starterset.DecideStarterSetRename, cmd, history...)
}

func (f fixture) status(t *testing.T, history ...domain.Event) starterset.Status {
	t.Helper()
	return evolve(t, starterset.StarterSetDeleteBoundary(f.id), history...).Status
}

func (f fixture) setGrantDecksCommand(t *testing.T, values ...int64) starterset.StarterSetSetGrantDecksCommand {
	t.Helper()
	return starterset.StarterSetSetGrantDecksCommand{StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, values...), ChangedByOperatorID: f.operatorID}
}

func (f fixture) setUnlockBoardsCommand(t *testing.T, values ...int64) starterset.StarterSetSetUnlockBoardsCommand {
	t.Helper()
	return starterset.StarterSetSetUnlockBoardsCommand{StarterSetID: f.id, BoardIDs: boardIDs(t, values...), ChangedByOperatorID: f.operatorID}
}

func (f fixture) setUnlockNPCAvatarsCommand(t *testing.T, values ...int64) starterset.StarterSetSetUnlockNPCAvatarsCommand {
	t.Helper()
	return starterset.StarterSetSetUnlockNPCAvatarsCommand{StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, values...), ChangedByOperatorID: f.operatorID}
}

// コマンドを動かす側と同じく、割り当てるものを読むタグにした境界
func (f fixture) setGrantDecksBoundary(cmd starterset.StarterSetSetGrantDecksCommand) domain.Boundary[starterset.StarterSetSetGrantDecksState] {
	return starterset.StarterSetSetGrantDecksBoundary(f.id, cmd.GrantDeckIDs)
}

func (f fixture) setUnlockBoardsBoundary(cmd starterset.StarterSetSetUnlockBoardsCommand) domain.Boundary[starterset.StarterSetSetUnlockBoardsState] {
	return starterset.StarterSetSetUnlockBoardsBoundary(f.id, cmd.BoardIDs)
}

func (f fixture) setUnlockNPCAvatarsBoundary(
	cmd starterset.StarterSetSetUnlockNPCAvatarsCommand,
) domain.Boundary[starterset.StarterSetSetUnlockNPCAvatarsState] {
	return starterset.StarterSetSetUnlockNPCAvatarsBoundary(f.id, cmd.NPCAvatarIDs)
}

func (f fixture) setGrantDecks(t *testing.T, cmd starterset.StarterSetSetGrantDecksCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.setGrantDecksBoundary(cmd), starterset.DecideStarterSetSetGrantDecks, cmd, history...)
}

func (f fixture) setUnlockBoards(t *testing.T, cmd starterset.StarterSetSetUnlockBoardsCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.setUnlockBoardsBoundary(cmd), starterset.DecideStarterSetSetUnlockBoards, cmd, history...)
}

func (f fixture) setUnlockNPCAvatars(t *testing.T, cmd starterset.StarterSetSetUnlockNPCAvatarsCommand, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.setUnlockNPCAvatarsBoundary(cmd), starterset.DecideStarterSetSetUnlockNPCAvatars, cmd, history...)
}

func (f fixture) grantDecks(t *testing.T, history ...domain.Event) []grantdeck.ID {
	t.Helper()
	return evolve(t, starterset.StarterSetSetGrantDecksBoundary(f.id, nil), history...).GrantDeckIDs
}

func (f fixture) unlockBoards(t *testing.T, history ...domain.Event) []board.ID {
	t.Helper()
	return evolve(t, starterset.StarterSetSetUnlockBoardsBoundary(f.id, nil), history...).BoardIDs
}

func (f fixture) unlockNPCAvatars(t *testing.T, history ...domain.Event) []npcavatar.ID {
	t.Helper()
	return evolve(t, starterset.StarterSetSetUnlockNPCAvatarsBoundary(f.id, nil), history...).NPCAvatarIDs
}

func grantDeckIDs(t *testing.T, values ...int64) []grantdeck.ID {
	t.Helper()
	ids := make([]grantdeck.ID, len(values))
	for i, value := range values {
		ids[i] = grantdecktest.ID(t, value)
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

// 配布デッキの記録（ライフサイクルのタグに書く登録と公開・使用不可）。スターターセットの判断はライフサイクルの状態だけを読む
func registeredGrantDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &grantdeck.GrantDeckRegisteredEvent{GrantDeckID: grantdecktest.ID(t, value)})
	}
	return events
}

func publishedGrantDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredGrantDecks(t, values...)
	for _, value := range values {
		events = append(events, &grantdeck.GrantDeckPublishedEvent{GrantDeckID: grantdecktest.ID(t, value)})
	}
	return events
}

func retiredGrantDecks(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &grantdeck.GrantDeckRetiredEvent{GrantDeckID: grantdecktest.ID(t, value)})
	}
	return events
}

func registeredBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &board.BoardRegisteredEvent{BoardID: boardtest.ID(t, value)})
	}
	return events
}

func publishedBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredBoards(t, values...)
	for _, value := range values {
		events = append(events, &board.BoardPublishedEvent{BoardID: boardtest.ID(t, value)})
	}
	return events
}

func retiredBoards(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &board.BoardRetiredEvent{BoardID: boardtest.ID(t, value)})
	}
	return events
}

func registeredNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcavatar.NPCAvatarRegisteredEvent{NPCAvatarID: npcavatartest.ID(t, value)})
	}
	return events
}

func publishedNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	events := registeredNPCAvatars(t, values...)
	for _, value := range values {
		events = append(events, &npcavatar.NPCAvatarPublishedEvent{NPCAvatarID: npcavatartest.ID(t, value)})
	}
	return events
}

func retiredNPCAvatars(t *testing.T, values ...int64) []domain.Event {
	t.Helper()
	var events []domain.Event
	for _, value := range values {
		events = append(events, &npcavatar.NPCAvatarRetiredEvent{NPCAvatarID: npcavatartest.ID(t, value)})
	}
	return events
}
