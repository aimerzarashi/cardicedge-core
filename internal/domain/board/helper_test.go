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

// 同じオペレーター・範囲で操作する、ほかの ID のボード
func (f fixture) other(t *testing.T, value int64) fixture {
	t.Helper()
	f.id = boardtest.ID(t, value)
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

func (f fixture) registerCommand(name board.Name) board.BoardRegisterCommand {
	return board.BoardRegisterCommand{BoardID: f.id, PublicID: publicID, Name: name, Rules: f.rules, RegisteredByOperatorID: f.operatorID}
}

// 登録した後の記録（登録と名前の登録の 2 つのイベント）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	boardName := boardtest.Name(t, name)
	return decide(t, board.BoardRegisterBoundary(f.id, boardName), board.DecideBoardRegister, f.registerCommand(boardName), history...)
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "草原")
}

func (f fixture) published(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.publish(t, history...))
}

func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, board.BoardPublishBoundary(f.id), board.DecideBoardPublish, board.BoardPublishCommand{BoardID: f.id, PublishedByOperatorID: f.operatorID}, history...)
}

func (f fixture) retire(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, board.BoardRetireBoundary(f.id), board.DecideBoardRetire, board.BoardRetireCommand{BoardID: f.id, RetiredByOperatorID: f.operatorID}, history...)
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, board.BoardDeleteBoundary(f.id), board.DecideBoardDelete, board.BoardDeleteCommand{BoardID: f.id, DeletedByOperatorID: f.operatorID}, history...)
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	boardName := boardtest.Name(t, name)
	return decide(t, board.BoardRenameBoundary(f.id, boardName), board.DecideBoardRename, board.BoardRenameCommand{BoardID: f.id, Name: boardName, ChangedByOperatorID: f.operatorID}, history...)
}

func (f fixture) changeLayout(t *testing.T, layout board.Layout, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, board.BoardChangeLayoutBoundary(f.id), board.DecideBoardChangeLayout, board.BoardChangeLayoutCommand{BoardID: f.id, Layout: layout, ChangedByOperatorID: f.operatorID}, history...)
}

func (f fixture) changeDefaultRules(t *testing.T, rules board.DefaultRules, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, board.BoardChangeDefaultRulesBoundary(f.id), board.DecideBoardChangeDefaultRules, board.BoardChangeDefaultRulesCommand{
		BoardID: f.id, DefaultRules: rules, ChangedByOperatorID: f.operatorID,
	}, history...)
}

// 登録したボードのレイアウトを layout に変えた記録
func (f fixture) withLayout(t *testing.T, layout board.Layout) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.changeLayout(t, layout, history...))
}

func (f fixture) status(t *testing.T, history ...domain.Event) board.Status {
	t.Helper()
	return evolve(t, board.BoardPublishBoundary(f.id), history...).Status
}

func (f fixture) layout(t *testing.T, history ...domain.Event) board.Layout {
	t.Helper()
	return evolve(t, board.BoardChangeLayoutBoundary(f.id), history...).Layout
}

func (f fixture) defaultRules(t *testing.T, history ...domain.Event) board.DefaultRules {
	t.Helper()
	return evolve(t, board.BoardChangeDefaultRulesBoundary(f.id), history...).DefaultRules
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
