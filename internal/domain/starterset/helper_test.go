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

type decideFunc[C any] func(starterset.StarterSetState, C, time.Time) ([]domain.Event, error)

// Decide して、出たイベントを 1 回の保存として当てる。変わらない操作ではイベントが無く、状態もそのまま
func apply[C any](t *testing.T, state starterset.StarterSetState, decide decideFunc[C], cmd C) (starterset.StarterSetState, []domain.Event) {
	t.Helper()
	events, err := decide(state, cmd, changedAt)
	require.NoError(t, err)
	if len(events) == 0 {
		return state, events
	}
	return saved(t, state, events), events
}

// 保存したものとして、状態と同じ境界で当てる。位置は今の位置の次から振る
func saved(t *testing.T, state starterset.StarterSetState, events []domain.Event) starterset.StarterSetState {
	t.Helper()
	var evolve func(starterset.StarterSetState, []domain.RecordedEvent) (starterset.StarterSetState, error)
	var position int64
	switch s := state.(type) {
	case starterset.StarterSetGrantDecks:
		evolve, position = starterset.EvolveStarterSetGrantDecks, s.Position
	case starterset.StarterSetUnlockBoards:
		evolve, position = starterset.EvolveStarterSetUnlockBoards, s.Position
	case starterset.StarterSetUnlockNPCAvatars:
		evolve, position = starterset.EvolveStarterSetUnlockNPCAvatars, s.Position
	case starterset.StarterSetLifecycle:
		evolve, position = starterset.EvolveStarterSetLifecycle, s.Position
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
	events, err := starterset.DecideStarterSetRegister(
		starterset.StarterSetInitialState(f.id), starterset.StarterSetRegisterCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt,
	)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events
}

// 登録のイベントを位置 1 から保存したものとして、境界ごとに読む
func (f fixture) boundary(
	t *testing.T, evolve func(starterset.StarterSetState, []domain.RecordedEvent) (starterset.StarterSetState, error), initial starterset.StarterSetState,
) starterset.StarterSetState {
	t.Helper()
	state, err := evolve(initial, recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

func (f fixture) grantDecksBoundary(t *testing.T) starterset.StarterSetState {
	t.Helper()
	return f.boundary(t, starterset.EvolveStarterSetGrantDecks, starterset.StarterSetGrantDecksInitialState(f.id))
}

func (f fixture) unlockBoardsBoundary(t *testing.T) starterset.StarterSetState {
	t.Helper()
	return f.boundary(t, starterset.EvolveStarterSetUnlockBoards, starterset.StarterSetUnlockBoardsInitialState(f.id))
}

func (f fixture) unlockNPCAvatarsBoundary(t *testing.T) starterset.StarterSetState {
	t.Helper()
	return f.boundary(t, starterset.EvolveStarterSetUnlockNPCAvatars, starterset.StarterSetUnlockNPCAvatarsInitialState(f.id))
}

// 準備中
func (f fixture) draftLifecycle(t *testing.T) starterset.StarterSetState {
	t.Helper()
	return f.boundary(t, starterset.EvolveStarterSetLifecycle, starterset.StarterSetLifecycleInitialState(f.id))
}

// 公開中のセットが無い公開の枠で公開した後の、ライフサイクルの状態と、公開のイベント
func (f fixture) publish(t *testing.T) (starterset.StarterSetState, []domain.Event) {
	t.Helper()
	lifecycle := f.draftLifecycle(t)
	events, err := starterset.DecideStarterSetPublish(lifecycle, publication(t), starterset.StarterSetPublishCommand{PublishedByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	return saved(t, lifecycle, events), events
}

func (f fixture) publishedLifecycle(t *testing.T) starterset.StarterSetState {
	t.Helper()
	state, _ := f.publish(t)
	return state
}

// 公開した後に使用不可にした、ライフサイクルの状態と、公開・使用不可のイベント
func (f fixture) retire(t *testing.T) (starterset.StarterSetState, []domain.Event) {
	t.Helper()
	published, publishEvents := f.publish(t)
	events, err := starterset.DecideStarterSetRetire(published, publication(t, publishEvents...), starterset.StarterSetRetireCommand{RetiredByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	return saved(t, published, events), append(publishEvents, events...)
}

func (f fixture) retiredLifecycle(t *testing.T) starterset.StarterSetState {
	t.Helper()
	state, _ := f.retire(t)
	return state
}

func (f fixture) setGrantDecksCommand(ids ...grantdeck.ID) starterset.StarterSetSetGrantDecksCommand {
	return starterset.StarterSetSetGrantDecksCommand{GrantDeckIDs: ids, ChangedByOperatorID: f.operatorID}
}

func (f fixture) setUnlockBoardsCommand(ids ...board.ID) starterset.StarterSetSetUnlockBoardsCommand {
	return starterset.StarterSetSetUnlockBoardsCommand{BoardIDs: ids, ChangedByOperatorID: f.operatorID}
}

func (f fixture) setUnlockNPCAvatarsCommand(ids ...npcavatar.ID) starterset.StarterSetSetUnlockNPCAvatarsCommand {
	return starterset.StarterSetSetUnlockNPCAvatarsCommand{NPCAvatarIDs: ids, ChangedByOperatorID: f.operatorID}
}

// 削除したスターターセットを、配るデッキの境界で読んだ状態
func (f fixture) deletedGrantDecks(t *testing.T) starterset.StarterSetState {
	t.Helper()
	grantDecks := f.grantDecksBoundary(t)
	events, err := starterset.DecideStarterSetDelete(
		grantDecks, f.unlockBoardsBoundary(t), f.unlockNPCAvatarsBoundary(t), f.draftLifecycle(t),
		ownerState(t, f.id, registerName(t, f.id, "消すセット")...), starterset.StarterSetDeleteCommand{}, changedAt,
	)
	require.NoError(t, err)
	return saved(t, grantDecks, events)
}

// history を位置 1 から保存したものとして、公開の枠のタグで読んだ公開の枠
func publication(t *testing.T, history ...domain.Event) starterset.StarterSetPublicationState {
	t.Helper()
	state, err := starterset.EvolveStarterSetPublication(loaded(history, starterset.StarterSetPublicationTag()))
	require.NoError(t, err)
	return state
}

// 1 つのタグの版。状態の Versions の項目に直接書くと factory_enforcer が止めるため、関数で作る
func versionsOf(tag domain.Tag, version int64) domain.Versions {
	return domain.Versions{tag: version}
}

func grantDecksOf(t *testing.T, state starterset.StarterSetState) []grantdeck.ID {
	t.Helper()
	s, ok := state.(starterset.StarterSetGrantDecks)
	require.True(t, ok)
	return s.GrantDeckIDs
}

func statusOf(t *testing.T, state starterset.StarterSetState) starterset.Status {
	t.Helper()
	s, ok := state.(starterset.StarterSetLifecycle)
	require.True(t, ok)
	return s.Status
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

func registerName(t *testing.T, starterSetID starterset.ID, name string) []domain.Event {
	t.Helper()
	events, err := starterset.DecideStarterSetNameRegister(starterset.StarterSetNameState{}, starterset.StarterSetNameRegisterCommand{StarterSetID: starterSetID, Name: startersettest.Name(t, name)}, registeredAt)
	require.NoError(t, err)
	return events
}

// history の後に、starterSetID の名前を name に変える
func renameName(t *testing.T, starterSetID starterset.ID, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := starterset.DecideStarterSetNameChange(nameState(t, starterSetID, name, history...), starterset.StarterSetNameChangeCommand{StarterSetID: starterSetID, Name: startersettest.Name(t, name)}, changedAt)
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

// starterSetID のスターターセットと name の名前のタグで読んだ名簿
func nameState(t *testing.T, starterSetID starterset.ID, name string, history ...domain.Event) starterset.StarterSetNameState {
	t.Helper()
	read := []domain.Tag{starterset.StarterSetNameOwnerTag(starterSetID), starterset.StarterSetNameTag(startersettest.Name(t, name))}
	state, err := starterset.EvolveStarterSetName(starterSetID, startersettest.Name(t, name), loaded(history, read...))
	require.NoError(t, err)
	return state
}

// starterSetID のスターターセットの持ち主のタグだけで読んだ名簿（削除のとき）
func ownerState(t *testing.T, starterSetID starterset.ID, history ...domain.Event) starterset.StarterSetNameState {
	t.Helper()
	state, err := starterset.EvolveStarterSetNameOwner(starterSetID, loaded(history, starterset.StarterSetNameOwnerTag(starterSetID)))
	require.NoError(t, err)
	return state
}
