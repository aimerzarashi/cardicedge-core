package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
)

// 変えても同じになる操作は、イベントを作らない（画面で見た revision を古くしないため）
func TestDecideChangeLayout_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	withLine := f.withLayout(t, lineLayout(t))
	otherOrder := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 2, 0, "checkpoint", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 0, 0, "base", "")},
		[]board.Connection{boardtest.Connection(t, 2, 0, 1, 0), boardtest.Connection(t, 1, 0, 0, 0)})
	tests := map[string][]domain.Event{
		"same_layout":                      f.changeLayout(t, lineLayout(t), withLine...),
		"same_layout_built_in_other_order": f.changeLayout(t, otherOrder, withLine...),
		"empty_layout_of_same_size":        f.changeLayout(t, board.EmptyLayout(boardtest.Size(t, 8, 8)), f.draft(t)...),
	}
	for name, events := range tests {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, events)
		})
	}
}

func TestDecideChangeLayout_EmitsTheDifferenceInOrder(t *testing.T) {
	f := newFixture(t)
	before := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 2, 0, "land", "fire"), boardtest.Tile(t, 0, 1, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 2, 0), boardtest.Connection(t, 0, 0, 0, 1)})
	// (2,0) を消して (2,1)・(1,1) を置き、(1,0) をチェックポイントにし、(0,1)-(1,1) をつなぐ。(0,0)-(0,1) は外す
	after := boardtest.Layout(t, boardtest.Size(t, 4, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "checkpoint", ""), boardtest.Tile(t, 0, 1, "land", "fire"), boardtest.Tile(t, 2, 1, "land", "fire"), boardtest.Tile(t, 1, 1, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 1, 2, 1), boardtest.Connection(t, 0, 1, 1, 1)})
	history := f.withLayout(t, before)

	events := f.changeLayout(t, after, history...)

	require.Equal(t, []domain.Event{&board.LayoutChangedEvent{
		EventMeta:           domain.NewEventMeta(changedAt),
		BoardID:             f.id,
		Size:                boardtest.Size(t, 4, 3),
		PlacedTiles:         []board.Tile{boardtest.Tile(t, 1, 1, "land", "fire"), boardtest.Tile(t, 2, 1, "land", "fire")},
		RemovedTiles:        []board.Position{boardtest.Position(t, 2, 0)},
		ChangedTiles:        []board.Tile{boardtest.Tile(t, 1, 0, "checkpoint", "")},
		Connected:           []board.Connection{boardtest.Connection(t, 0, 1, 1, 1), boardtest.Connection(t, 1, 1, 2, 1)},
		Disconnected:        []board.Connection{boardtest.Connection(t, 0, 0, 0, 1), boardtest.Connection(t, 1, 0, 2, 0)},
		Paired:              []board.Pair{},
		Unpaired:            []board.Pair{},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{board.LayoutSpecTag(f.id)}, events[0].WriteTags())
	require.Equal(t, after, f.layout(t, then(history, events)...))
}

func TestDecideChangeLayout_EmitsAChangedTileWhenOnlyTheElementChanges(t *testing.T) {
	f := newFixture(t)
	size := boardtest.Size(t, 2, 1)
	before := boardtest.Layout(t, size, []board.Tile{boardtest.Tile(t, 0, 0, "land", "fire"), boardtest.Tile(t, 1, 0, "land", "water")}, nil)
	after := boardtest.Layout(t, size, []board.Tile{boardtest.Tile(t, 0, 0, "land", "fire"), boardtest.Tile(t, 1, 0, "land", "multi")}, nil)

	events := f.changeLayout(t, after, f.withLayout(t, before)...)

	require.Len(t, events, 1)
	event := events[0].(*board.LayoutChangedEvent)
	require.Equal(t, []board.Tile{boardtest.Tile(t, 1, 0, "land", "multi")}, event.ChangedTiles)
	require.Empty(t, event.PlacedTiles)
	require.Empty(t, event.RemovedTiles)
}

// 大きさは変わらなくても持つ（変わったときだけ持つと、null を許す項目になるため）
func TestDecideChangeLayout_CarriesTheSizeEvenWhenItIsTheSame(t *testing.T) {
	f := newFixture(t)
	layout := boardtest.Layout(t, boardtest.Size(t, 8, 8), []board.Tile{boardtest.Tile(t, 7, 7, "land", "fire")}, nil)

	events := f.changeLayout(t, layout, f.draft(t)...)

	event := events[0].(*board.LayoutChangedEvent)
	require.Equal(t, boardtest.Size(t, 8, 8), event.Size)
	require.Equal(t, []board.Tile{boardtest.Tile(t, 7, 7, "land", "fire")}, event.PlacedTiles)
}

// 大きさだけを変えたときも、マスの差分は空でイベントを作る。一覧は空でも nil にしない
func TestDecideChangeLayout_EmitsTheSizeAloneWhenOnlyTheSizeChanges(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	size := boardtest.Size(t, 5, 6)

	events := f.changeLayout(t, board.EmptyLayout(size), history...)

	require.Equal(t, []domain.Event{&board.LayoutChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, Size: size,
		PlacedTiles: []board.Tile{}, RemovedTiles: []board.Position{}, ChangedTiles: []board.Tile{},
		Connected: []board.Connection{}, Disconnected: []board.Connection{}, Paired: []board.Pair{}, Unpaired: []board.Pair{},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, size, f.layout(t, then(history, events)...).Size())
}

// マスを消すと、そのマスのつながりも切れる（前と後の集合の差なので Disconnected に入る）
func TestDecideChangeLayout_DisconnectsTheConnectionsOfARemovedTile(t *testing.T) {
	f := newFixture(t)
	after := boardtest.Layout(t, boardtest.Size(t, 3, 3), []board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0)})

	events := f.changeLayout(t, after, f.withLayout(t, lineLayout(t))...)

	event := events[0].(*board.LayoutChangedEvent)
	require.Equal(t, []board.Position{boardtest.Position(t, 2, 0)}, event.RemovedTiles)
	require.Equal(t, []board.Connection{boardtest.Connection(t, 1, 0, 2, 0)}, event.Disconnected)
	require.Empty(t, event.Connected)
}

func TestDecideChangeLayout_EmitsThePairDifferenceInOrder(t *testing.T) {
	f := newFixture(t)
	size := boardtest.Size(t, 4, 2)
	tiles := []board.Tile{
		boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 3, 0, "warp", ""), boardtest.Tile(t, 0, 1, "warp", ""), boardtest.Tile(t, 3, 1, "warp", ""),
		boardtest.Tile(t, 1, 1, "bridge", ""), boardtest.Tile(t, 2, 1, "bridge", ""),
	}
	before := boardtest.Layout(t, size, tiles, nil, boardtest.Pair(t, 0, 0, 3, 0), boardtest.Pair(t, 1, 1, 2, 1))
	after := boardtest.Layout(t, size, tiles, nil, boardtest.Pair(t, 0, 0, 0, 1), boardtest.Pair(t, 3, 1, 3, 0), boardtest.Pair(t, 1, 1, 2, 1))
	history := f.withLayout(t, before)

	events := f.changeLayout(t, after, history...)

	event := events[0].(*board.LayoutChangedEvent)
	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 0, 1), boardtest.Pair(t, 3, 0, 3, 1)}, event.Paired)
	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 3, 0)}, event.Unpaired)
	require.Empty(t, event.PlacedTiles)
	require.Equal(t, after, f.layout(t, then(history, events)...))
}

// マスを消すと、そのマスの対も切れる（前と後の集合の差なので Unpaired に入る）。種類を変えて対にできなくなった場合も同じ
func TestDecideChangeLayout_UnpairsThePairsOfARemovedOrChangedTile(t *testing.T) {
	f := newFixture(t)
	size := boardtest.Size(t, 3, 1)
	tiles := []board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "warp", ""), boardtest.Tile(t, 2, 0, "bridge", "")}
	withPairs := f.withLayout(t, boardtest.Layout(t, size, tiles, nil, boardtest.Pair(t, 0, 0, 1, 0)))
	removed := boardtest.Layout(t, size, tiles[:1], nil)
	changed := boardtest.Layout(t, size, []board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "sanctuary", ""), tiles[2]}, nil)

	removedEvents := f.changeLayout(t, removed, withPairs...)
	changedEvents := f.changeLayout(t, changed, withPairs...)

	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)}, removedEvents[0].(*board.LayoutChangedEvent).Unpaired)
	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)}, changedEvents[0].(*board.LayoutChangedEvent).Unpaired)
}

// レイアウトの変更は、自分のレイアウトのタグとライフサイクルだけを読む（既定のルールの変更と互いの revision を古くしない）
func TestChangeLayoutCommand_ReadsOnlyItsOwnSpecAndLifecycle(t *testing.T) {
	f := newFixture(t)

	tags := f.changeLayoutCommand(lineLayout(t)).RevisionTags()

	require.ElementsMatch(t, []domain.Tag{board.LayoutSpecTag(f.id), board.LifecycleTag(f.id)}, tags)
}

func TestDecideChangeLayout_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: unregistered, want: board.ErrBoardNotFound},
		"deleted":      {history: fixture.deleted, want: board.ErrBoardDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.changeLayoutCommand(lineLayout(t)), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 範囲は書くときにだけ確かめ、保存済みのイベントを読み直すときは確かめない（範囲を後で下げても読めるように）
func TestEvolveChangeLayout_KeepsTheRegisteredSizeOutsideTheCurrentRange(t *testing.T) {
	f := newFixture(t)
	event := &board.RegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), BoardID: f.id, PublicID: publicID, Width: boardtest.Width(t, 33), Height: boardtest.Height(t, 8),
		DefaultRules: initialDefaultRules(t), RegisteredByOperatorID: f.operatorID,
	}

	layout := f.layout(t, event)

	require.Equal(t, 33, layout.Size().Width.Int())
}

// 保存済みのイベントが決まりを破る状態を作るなら、黙って受け入れず止める
func TestEvolveChangeLayout_RejectsAChangeThatBreaksTheLayoutRules(t *testing.T) {
	f := newFixture(t)
	withLine := f.withLayout(t, lineLayout(t))
	tests := map[string]*board.LayoutChangedEvent{
		// (2,0) を消しても (1,0)-(2,0) のつながりが残る
		"removed_tile_keeps_connection": {RemovedTiles: []board.Position{boardtest.Position(t, 2, 0)}},
		// 拠点と土地は対にできない
		"pair_of_unpairable_tiles": {Paired: []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)}},
	}
	for name, event := range tests {
		t.Run(name, func(t *testing.T) {
			event.BoardID, event.Size = f.id, boardtest.Size(t, 3, 3)
			command := f.changeLayoutCommand(lineLayout(t))

			_, err := command.Evolve(load(command, then(withLine, []domain.Event{event})...))

			require.ErrorIs(t, err, board.ErrInvalidLayout)
		})
	}
}
