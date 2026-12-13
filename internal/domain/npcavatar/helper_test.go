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

type decideFunc[C any] func(npcavatar.NPCAvatarState, C, time.Time) ([]domain.Event, error)

// Decide して、出たイベントを 1 回の保存として当てる。変わらない操作ではイベントが無く、状態もそのまま
func apply[C any](t *testing.T, state npcavatar.NPCAvatarState, decide decideFunc[C], cmd C) (npcavatar.NPCAvatarState, []domain.Event) {
	t.Helper()
	events, err := decide(state, cmd, changedAt)
	require.NoError(t, err)
	if len(events) == 0 {
		return state, events
	}
	return saved(t, state, events), events
}

// 保存したものとして、状態と同じ境界で当てる。位置は今の位置の次から振る
func saved(t *testing.T, state npcavatar.NPCAvatarState, events []domain.Event) npcavatar.NPCAvatarState {
	t.Helper()
	var evolve func(npcavatar.NPCAvatarState, []domain.RecordedEvent) (npcavatar.NPCAvatarState, error)
	var position int64
	switch s := state.(type) {
	case npcavatar.NPCAvatarDecks:
		evolve, position = npcavatar.EvolveNPCAvatarDecks, s.Position
	case npcavatar.NPCAvatarMindsets:
		evolve, position = npcavatar.EvolveNPCAvatarMindsets, s.Position
	case npcavatar.NPCAvatarLifecycle:
		evolve, position = npcavatar.EvolveNPCAvatarLifecycle, s.Position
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
	events, err := npcavatar.DecideNPCAvatarRegister(
		npcavatar.NPCAvatarInitialState(f.id), npcavatar.NPCAvatarRegisterCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, registeredAt,
	)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events
}

// 登録のイベントを位置 1 から保存したものとして、使うデッキの境界で読む
func (f fixture) decksBoundary(t *testing.T) npcavatar.NPCAvatarState {
	t.Helper()
	state, err := npcavatar.EvolveNPCAvatarDecks(npcavatar.NPCAvatarDecksInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、使う思考パターンの境界で読む
func (f fixture) mindsetsBoundary(t *testing.T) npcavatar.NPCAvatarState {
	t.Helper()
	state, err := npcavatar.EvolveNPCAvatarMindsets(npcavatar.NPCAvatarMindsetsInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、ライフサイクルの状態の境界で読む（準備中）
func (f fixture) draftLifecycle(t *testing.T) npcavatar.NPCAvatarState {
	t.Helper()
	state, err := npcavatar.EvolveNPCAvatarLifecycle(npcavatar.NPCAvatarLifecycleInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

func (f fixture) publishedLifecycle(t *testing.T) npcavatar.NPCAvatarState {
	t.Helper()
	next, events := apply(t, f.draftLifecycle(t), npcavatar.DecideNPCAvatarPublish, npcavatar.NPCAvatarPublishCommand{PublishedByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) retiredLifecycle(t *testing.T) npcavatar.NPCAvatarState {
	t.Helper()
	next, events := apply(t, f.publishedLifecycle(t), npcavatar.DecideNPCAvatarRetire, npcavatar.NPCAvatarRetireCommand{RetiredByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) setDecksCommand(deckIDs ...npcdeck.ID) npcavatar.NPCAvatarSetDecksCommand {
	return npcavatar.NPCAvatarSetDecksCommand{NPCDeckIDs: deckIDs, ChangedByOperatorID: f.operatorID}
}

func (f fixture) setMindsetsCommand(mindsetIDs ...npcmindset.ID) npcavatar.NPCAvatarSetMindsetsCommand {
	return npcavatar.NPCAvatarSetMindsetsCommand{NPCMindsetIDs: mindsetIDs, ChangedByOperatorID: f.operatorID}
}

// 削除した NPC のアバターを、使うデッキの境界で読んだ状態
func (f fixture) deletedDecks(t *testing.T) npcavatar.NPCAvatarState {
	t.Helper()
	decks := f.decksBoundary(t)
	events, err := npcavatar.DecideNPCAvatarDelete(
		decks, f.mindsetsBoundary(t), f.draftLifecycle(t), ownerState(t, f.id, registerName(t, f.id, "消すアバター")...), npcavatar.NPCAvatarDeleteCommand{}, changedAt,
	)
	require.NoError(t, err)
	return saved(t, decks, events)
}

func decksOf(t *testing.T, state npcavatar.NPCAvatarState) []npcdeck.ID {
	t.Helper()
	s, ok := state.(npcavatar.NPCAvatarDecks)
	require.True(t, ok)
	return s.NPCDeckIDs
}

func mindsetsOf(t *testing.T, state npcavatar.NPCAvatarState) []npcmindset.ID {
	t.Helper()
	s, ok := state.(npcavatar.NPCAvatarMindsets)
	require.True(t, ok)
	return s.NPCMindsetIDs
}

func statusOf(t *testing.T, state npcavatar.NPCAvatarState) npcavatar.Status {
	t.Helper()
	s, ok := state.(npcavatar.NPCAvatarLifecycle)
	require.True(t, ok)
	return s.Status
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

func registerName(t *testing.T, npcAvatarID npcavatar.ID, name string) []domain.Event {
	t.Helper()
	events, err := npcavatar.DecideNPCAvatarNameRegister(npcavatar.NPCAvatarNameState{}, npcavatar.NPCAvatarNameRegisterCommand{NPCAvatarID: npcAvatarID, Name: npcavatartest.Name(t, name)}, registeredAt)
	require.NoError(t, err)
	return events
}

// history の後に、npcAvatarID の名前を name に変える
func renameName(t *testing.T, npcAvatarID npcavatar.ID, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := npcavatar.DecideNPCAvatarNameChange(nameState(t, npcAvatarID, name, history...), npcavatar.NPCAvatarNameChangeCommand{NPCAvatarID: npcAvatarID, Name: npcavatartest.Name(t, name)}, changedAt)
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

// npcAvatarID の NPC のアバターと name の名前のタグで読んだ名簿
func nameState(t *testing.T, npcAvatarID npcavatar.ID, name string, history ...domain.Event) npcavatar.NPCAvatarNameState {
	t.Helper()
	read := []domain.Tag{npcavatar.NPCAvatarNameOwnerTag(npcAvatarID), npcavatar.NPCAvatarNameTag(npcavatartest.Name(t, name))}
	state, err := npcavatar.EvolveNPCAvatarName(npcAvatarID, npcavatartest.Name(t, name), loaded(history, read...))
	require.NoError(t, err)
	return state
}

// npcAvatarID の NPC のアバターの持ち主のタグだけで読んだ名簿（削除のとき）
func ownerState(t *testing.T, npcAvatarID npcavatar.ID, history ...domain.Event) npcavatar.NPCAvatarNameState {
	t.Helper()
	state, err := npcavatar.EvolveNPCAvatarNameOwner(npcAvatarID, loaded(history, npcavatar.NPCAvatarNameOwnerTag(npcAvatarID)))
	require.NoError(t, err)
	return state
}
