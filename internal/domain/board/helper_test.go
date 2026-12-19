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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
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

// 何も無い履歴
func unregistered(fixture, *testing.T) []domain.Event {
	return nil
}

func (f fixture) registerCommand(t *testing.T, name string) board.RegisterCommand {
	t.Helper()
	return board.RegisterCommand{
		BoardID: f.id, PublicID: publicID, Name: boardtest.Name(t, name), Rules: f.rules, RegisteredByOperatorID: f.operatorID,
	}
}

// 登録した後の記録（名前も持つ登録のイベント 1 つ）
func (f fixture) register(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.registerCommand(t, name), history...)
}

func (f fixture) draft(t *testing.T) []domain.Event {
	t.Helper()
	return f.register(t, "草原")
}

// 使用可で公開できる記録（richLayout と publishedRules に変えた後）
func (f fixture) publishable(t *testing.T) []domain.Event {
	t.Helper()
	history := f.draft(t)
	history = then(history, f.changeLayout(t, richLayout(t), history...))
	return then(history, f.changeDefaultRules(t, publishedRules(t), history...))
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

func (f fixture) publishCommand() board.PublishCommand {
	return board.PublishCommand{BoardID: f.id, SizeRange: f.rules, PublishedByOperatorID: f.operatorID}
}

func (f fixture) publish(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.publishCommand(), history...)
}

// 公開のイベントの期待値。中身は引数で渡し、公開のコマンドが持ち出す項目をすべて比べる
func (f fixture) snapshot(t *testing.T, availability master.Availability, layout board.Layout, rules board.DefaultRules) *board.PublishedEvent {
	t.Helper()
	return &board.PublishedEvent{
		EventMeta:             domain.NewEventMeta(changedAt),
		BoardID:               f.id,
		Name:                  boardtest.Name(t, "草原"),
		Availability:          availability,
		Size:                  layout.Size(),
		Tiles:                 layout.Tiles(),
		Connections:           layout.Connections(),
		Pairs:                 layout.Pairs(),
		DefaultRules:          rules,
		PublishedByOperatorID: f.operatorID,
	}
}

func (f fixture) changeAvailabilityCommand(availability master.Availability) board.ChangeAvailabilityCommand {
	return board.ChangeAvailabilityCommand{BoardID: f.id, Availability: availability, ChangedByOperatorID: f.operatorID}
}

func (f fixture) changeAvailability(t *testing.T, availability master.Availability, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.changeAvailabilityCommand(availability), history...)
}

func (f fixture) availability(t *testing.T, history ...domain.Event) master.Availability {
	t.Helper()
	return evolve(t, f.changeAvailabilityCommand(master.AvailabilityAvailable), history...).Availability
}

func (f fixture) deleteCommand() board.DeleteCommand {
	return board.DeleteCommand{BoardID: f.id, DeletedByOperatorID: f.operatorID}
}

func (f fixture) delete(t *testing.T, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.deleteCommand(), history...)
}

func (f fixture) renameCommand(t *testing.T, name string) board.RenameCommand {
	t.Helper()
	return board.RenameCommand{BoardID: f.id, Name: boardtest.Name(t, name), ChangedByOperatorID: f.operatorID}
}

func (f fixture) rename(t *testing.T, name string, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.renameCommand(t, name), history...)
}

func (f fixture) changeLayoutCommand(layout board.Layout) board.ChangeLayoutCommand {
	return board.ChangeLayoutCommand{BoardID: f.id, Layout: layout, ChangedByOperatorID: f.operatorID}
}

func (f fixture) changeLayout(t *testing.T, layout board.Layout, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.changeLayoutCommand(layout), history...)
}

func (f fixture) changeDefaultRulesCommand(rules board.DefaultRules) board.ChangeDefaultRulesCommand {
	return board.ChangeDefaultRulesCommand{BoardID: f.id, DefaultRules: rules, ChangedByOperatorID: f.operatorID}
}

func (f fixture) changeDefaultRules(t *testing.T, rules board.DefaultRules, history ...domain.Event) []domain.Event {
	t.Helper()
	return decide(t, f.changeDefaultRulesCommand(rules), history...)
}

// 登録したボードのレイアウトを layout に変えた記録
func (f fixture) withLayout(t *testing.T, layout board.Layout) []domain.Event {
	t.Helper()
	history := f.draft(t)
	return then(history, f.changeLayout(t, layout, history...))
}

func (f fixture) layout(t *testing.T, history ...domain.Event) board.Layout {
	t.Helper()
	return evolve(t, f.changeLayoutCommand(board.EmptyLayout(boardtest.Size(t, 1, 1))), history...).Layout
}

func (f fixture) defaultRules(t *testing.T, history ...domain.Event) board.DefaultRules {
	t.Helper()
	return evolve(t, f.changeDefaultRulesCommand(initialDefaultRules(t)), history...).DefaultRules
}

// 拠点 → 土地 → チェックポイントが横に並ぶ 3×3
func lineLayout(t *testing.T) board.Layout {
	t.Helper()
	return boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 2, 0, "checkpoint", "")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 2, 0)})
}

// 公開の中身の全項目（マス・つながり・対）を持つ 4×2。対の端は、つながりでなく対で拠点から行ける
func richLayout(t *testing.T) board.Layout {
	t.Helper()
	return boardtest.Layout(t, boardtest.Size(t, 4, 2),
		[]board.Tile{
			boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 2, 0, "checkpoint", ""),
			boardtest.Tile(t, 3, 0, "warp", ""), boardtest.Tile(t, 3, 1, "warp", ""),
		},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 2, 0), boardtest.Connection(t, 2, 0, 3, 0)},
		boardtest.Pair(t, 3, 0, 3, 1))
}

// 登録の直後と違う既定のルール（公開の中身が、登録の値でなく変えた後の値であることを確かめるため）
func publishedRules(t *testing.T) board.DefaultRules {
	t.Helper()
	return boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40)
}

func initialDefaultRules(t *testing.T) board.DefaultRules {
	t.Helper()
	return boardtest.DefaultRules(t, 8000, 600, 300, 100, 30, 1, 6, 100, 20)
}
