package board_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredAt = time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)
	changedAt    = registeredAt.Add(time.Hour)
	publicID     = uuid.MustParse("11111111-2222-3333-4444-555555555555")
)

type fixture struct {
	id         board.ID
	operatorID operator.ID
	// 大きさの範囲（既定の studio_rules と同じ 1〜32）。範囲を変えて確かめるテストは、コマンドの Rules を差し替える
	rules board.SizeRange
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	operatorID, err := operator.NewID(10)
	require.NoError(t, err)
	return fixture{id: boardtest.ID(t, 30), operatorID: operatorID, rules: boardtest.SizeRange(t, 1, 32)}
}

type decideFunc[C any] func(board.BoardState, C, time.Time) ([]domain.Event, error)

// Decide して、出たイベントを 1 回の保存として当てる。変わらない操作ではイベントが無く、状態もそのまま
func apply[C any](t *testing.T, state board.BoardState, decide decideFunc[C], cmd C) (board.BoardState, []domain.Event) {
	t.Helper()
	events, err := decide(state, cmd, changedAt)
	require.NoError(t, err)
	if len(events) == 0 {
		return state, events
	}
	return saved(t, state, events), events
}

// 保存したものとして、状態と同じ境界で当てる。位置は今の位置の次から振る
func saved(t *testing.T, state board.BoardState, events []domain.Event) board.BoardState {
	t.Helper()
	var evolve func(board.BoardState, []domain.RecordedEvent) (board.BoardState, error)
	var position int64
	switch s := state.(type) {
	case board.BoardLayout:
		evolve, position = board.EvolveBoardLayout, s.Position
	case board.BoardDefaultRules:
		evolve, position = board.EvolveBoardDefaultRules, s.Position
	case board.BoardLifecycle:
		evolve, position = board.EvolveBoardLifecycle, s.Position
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

func (f fixture) registerCommand() board.BoardRegisterCommand {
	return board.BoardRegisterCommand{PublicID: publicID, Rules: f.rules, RegisteredByOperatorID: f.operatorID}
}

func (f fixture) registerEvents(t *testing.T) []domain.Event {
	t.Helper()
	events, err := board.DecideBoardRegister(board.BoardInitialState(f.id), f.registerCommand(), registeredAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return events
}

// 登録のイベントを位置 1 から保存したものとして、レイアウトの境界で読む
func (f fixture) layoutBoundary(t *testing.T) board.BoardState {
	t.Helper()
	state, err := board.EvolveBoardLayout(board.BoardLayoutInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、既定のルールの境界で読む
func (f fixture) defaultRulesBoundary(t *testing.T) board.BoardState {
	t.Helper()
	state, err := board.EvolveBoardDefaultRules(board.BoardDefaultRulesInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

// 登録のイベントを位置 1 から保存したものとして、ライフサイクルの状態の境界で読む（準備中）
func (f fixture) draftLifecycle(t *testing.T) board.BoardState {
	t.Helper()
	state, err := board.EvolveBoardLifecycle(board.BoardLifecycleInitialState(f.id), recordedEvents(domain.Versions{}, 1, f.registerEvents(t)...))
	require.NoError(t, err)
	return state
}

func (f fixture) publishedLifecycle(t *testing.T) board.BoardState {
	t.Helper()
	next, events := apply(t, f.draftLifecycle(t), board.DecideBoardPublish, board.BoardPublishCommand{PublishedByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) retiredLifecycle(t *testing.T) board.BoardState {
	t.Helper()
	next, events := apply(t, f.publishedLifecycle(t), board.DecideBoardRetire, board.BoardRetireCommand{RetiredByOperatorID: f.operatorID})
	require.Len(t, events, 1)
	return next
}

func (f fixture) changeLayoutCommand(layout board.Layout) board.BoardChangeLayoutCommand {
	return board.BoardChangeLayoutCommand{Layout: layout, ChangedByOperatorID: f.operatorID}
}

// 登録したボードのレイアウトを layout に変えた状態
func (f fixture) withLayout(t *testing.T, layout board.Layout) board.BoardState {
	t.Helper()
	next, events := apply(t, f.layoutBoundary(t), board.DecideBoardChangeLayout, f.changeLayoutCommand(layout))
	require.Len(t, events, 1)
	return next
}

// 削除したボードを、レイアウトの境界で読んだ状態
func (f fixture) deletedLayout(t *testing.T) board.BoardState {
	t.Helper()
	layout := f.layoutBoundary(t)
	events, err := board.DecideBoardDelete(layout, f.defaultRulesBoundary(t), f.draftLifecycle(t), ownerState(t, f.id, registerName(t, f.id, "消すボード")...), board.BoardDeleteCommand{}, changedAt)
	require.NoError(t, err)
	return saved(t, layout, events)
}

func layoutOf(t *testing.T, state board.BoardState) board.Layout {
	t.Helper()
	b, ok := state.(board.BoardLayout)
	require.True(t, ok)
	return b.Layout
}

func defaultRulesOf(t *testing.T, state board.BoardState) board.DefaultRules {
	t.Helper()
	b, ok := state.(board.BoardDefaultRules)
	require.True(t, ok)
	return b.DefaultRules
}

func statusOf(t *testing.T, state board.BoardState) board.Status {
	t.Helper()
	b, ok := state.(board.BoardLifecycle)
	require.True(t, ok)
	return b.Status
}

// 拠点 → 土地 → チェックポイントが横に並ぶ 3×3
func lineLayout(t *testing.T) board.Layout {
	t.Helper()
	return boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 2, 0, "checkpoint", "")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 2, 0)})
}

func initialDefaultRules(t *testing.T) board.DefaultRules {
	t.Helper()
	return boardtest.DefaultRules(t, 8000, 600, 300, 100, 30, 1, 6, 100, 20)
}

func registerName(t *testing.T, boardID board.ID, name string) []domain.Event {
	t.Helper()
	events, err := board.DecideBoardNameRegister(board.BoardNameState{}, board.BoardNameRegisterCommand{BoardID: boardID, Name: boardtest.Name(t, name)}, registeredAt)
	require.NoError(t, err)
	return events
}

// history の後に、boardID の名前を name に変える
func renameName(t *testing.T, boardID board.ID, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	events, err := board.DecideBoardNameChange(nameState(t, boardID, name, history...), board.BoardNameChangeCommand{BoardID: boardID, Name: boardtest.Name(t, name)}, changedAt)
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

// boardID のボードと name の名前のタグで読んだ名簿
func nameState(t *testing.T, boardID board.ID, name string, history ...domain.Event) board.BoardNameState {
	t.Helper()
	read := []domain.Tag{board.BoardNameOwnerTag(boardID), board.BoardNameTag(boardtest.Name(t, name))}
	state, err := board.EvolveBoardName(boardID, boardtest.Name(t, name), loaded(history, read...))
	require.NoError(t, err)
	return state
}

// boardID のボードの持ち主のタグだけで読んだ名簿（削除のとき）
func ownerState(t *testing.T, boardID board.ID, history ...domain.Event) board.BoardNameState {
	t.Helper()
	state, err := board.EvolveBoardNameOwner(boardID, loaded(history, board.BoardNameOwnerTag(boardID)))
	require.NoError(t, err)
	return state
}
