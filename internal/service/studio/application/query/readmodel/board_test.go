package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

var (
	boardRegisteredAt = time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	boardChangedAt    = time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
)

func TestBoard_RegisteredMakesEmptyDraftRowWithTheName(t *testing.T) {
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	boardID := boardtest.ID(t, 1)

	state := readmodel.Board{}.
		Evolve(6, &board.RegisteredEvent{
			EventMeta: domain.NewEventMeta(boardRegisteredAt), BoardID: boardID, PublicID: publicID, Name: boardtest.Name(t, "Ｆire 草原"),
			Width: boardtest.Width(t, 8), Height: boardtest.Height(t, 6), DefaultRules: board.InitialDefaultRules(), RegisteredByOperatorID: by,
		})

	require.Equal(t, publicID, state.BoardID)
	require.Equal(t, "fire 草原", state.SortName)
	require.Equal(t, readmodel.AvailabilityAvailable, state.Availability)
	require.Equal(t, readmodel.PublicationUnpublished, state.Publication)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	rules := readmodel.BoardDefaultRules{
		TargetMagic: 8000, StartingMagic: 600, LapBonus: 300, CheckpointBonus: 100, RoundLimit: 30,
		DiceMin: 1, DiceMax: 6, BaseLandValue: 100, LapBonusPerTerritory: 20,
	}
	require.Equal(t, readmodel.BoardMetadata{
		ID: publicID, Name: "Ｆire 草原", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 6, Width: 8, Height: 6,
		Tiles: []readmodel.BoardTile{}, Connections: []readmodel.BoardConnection{}, Pairs: []readmodel.BoardPair{},
		DefaultRules: rules,
		PublishProblems: []readmodel.BoardPublishProblem{
			{Kind: readmodel.BoardPublishProblemBaseCount, Positions: []readmodel.BoardPosition{}},
			{Kind: readmodel.BoardPublishProblemNoCheckpoint, Positions: []readmodel.BoardPosition{}},
		},
		RegisteredAt: boardRegisteredAt, UpdatedAt: boardRegisteredAt,
	}, state.Metadata)
}

// レイアウト以外の操作は、それぞれの値と revision・更新の日時と人を変える
func TestBoard_LaterEventsAdvanceRevision(t *testing.T) {
	boardID := boardtest.ID(t, 1)
	by := mustOperatorID(t, 12)
	rules := boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40)
	tests := map[string]struct {
		event        domain.Event
		availability readmodel.Availability
		publication  readmodel.Publication
		name         string
		rules        board.DefaultRules
	}{
		"name_changed": {
			event: &board.NameChangedEvent{
				EventMeta: domain.NewEventMeta(boardChangedAt), PreviousName: boardtest.Name(t, "草原"), Name: boardtest.Name(t, "Ｓand"),
				BoardID: boardID, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished,
			name:  "Ｓand",
			rules: board.InitialDefaultRules(),
		},
		"default_rules_changed": {
			event: &board.DefaultRulesChangedEvent{
				EventMeta: domain.NewEventMeta(boardChangedAt), BoardID: boardID, DefaultRules: rules, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished,
			name:  "草原",
			rules: rules,
		},
		"published": {
			event:        &board.PublishedEvent{EventMeta: domain.NewEventMeta(boardChangedAt), BoardID: boardID, PublishedByOperatorID: by},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationPublished,
			name:  "草原",
			rules: board.InitialDefaultRules(),
		},
		"availability_changed": {
			event:        &board.AvailabilityChangedEvent{EventMeta: domain.NewEventMeta(boardChangedAt), BoardID: boardID, Availability: master.AvailabilityUnavailable, ChangedByOperatorID: by},
			availability: readmodel.AvailabilityUnavailable, publication: readmodel.PublicationUnpublished,
			name:  "草原",
			rules: board.InitialDefaultRules(),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := registeredBoard(t, boardID).Evolve(9, tt.event)

			require.Equal(t, tt.availability, state.Availability)
			require.Equal(t, tt.publication, state.Publication)
			require.Equal(t, tt.availability, state.Metadata.Availability)
			require.Equal(t, tt.publication, state.Metadata.Publication)
			require.Equal(t, tt.name, state.Metadata.Name)
			require.Equal(t, domain.NormalizeName(tt.name), state.SortName)
			require.Equal(t, tt.rules.TargetMagic, state.Metadata.DefaultRules.TargetMagic)
			require.Equal(t, tt.rules.LapBonusPerTerritory, state.Metadata.DefaultRules.LapBonusPerTerritory)
			require.Equal(t, int64(9), state.Metadata.Revision)
			require.Equal(t, boardChangedAt, state.Metadata.UpdatedAt)
			require.Equal(t, by, state.UpdatedBy)
			require.Equal(t, mustOperatorID(t, 10), state.RegisteredBy)
		})
	}
}

// マスは y → x、つながりは a → b の順に並べる。差分を当てた結果が、入れた順によらず同じ並びになる
func TestBoard_LayoutChangeAppliesDifferenceInOrder(t *testing.T) {
	boardID := boardtest.ID(t, 1)
	by := mustOperatorID(t, 11)
	after := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 1, 1, "land", "fire"), boardtest.Tile(t, 2, 0, "base", ""), boardtest.Tile(t, 0, 0, "land", "fire"), boardtest.Tile(t, 1, 0, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 1, 1, 1, 0), boardtest.Connection(t, 0, 0, 1, 0)})

	state := registeredBoard(t, boardID).Evolve(7, layoutChanged(t, boardID, board.EmptyLayout(boardtest.Size(t, 8, 8)), after, by))

	require.Equal(t, []readmodel.BoardTile{
		{X: 0, Y: 0, Kind: readmodel.BoardTileKindLand, Element: readmodel.BoardTileElementFire},
		{X: 1, Y: 0, Kind: readmodel.BoardTileKindLand, Element: readmodel.BoardTileElementFire},
		{X: 2, Y: 0, Kind: readmodel.BoardTileKindBase},
		{X: 1, Y: 1, Kind: readmodel.BoardTileKindLand, Element: readmodel.BoardTileElementFire},
	}, state.Metadata.Tiles)
	require.Equal(t, []readmodel.BoardConnection{
		{A: readmodel.NewBoardPosition(0, 0), B: readmodel.NewBoardPosition(1, 0)},
		{A: readmodel.NewBoardPosition(1, 0), B: readmodel.NewBoardPosition(1, 1)},
	}, state.Metadata.Connections)
	require.Equal(t, 3, state.Metadata.Width)
	require.Equal(t, 3, state.Metadata.Height)
	require.Equal(t, int64(7), state.Metadata.Revision)
	require.Equal(t, boardChangedAt, state.Metadata.UpdatedAt)
	require.Equal(t, by, state.UpdatedBy)
}

// 消す・種類か属性を変える・小さくするを当て、切れたつながり・対も外れる
func TestBoard_LayoutChangeRemovesChangesAndResizes(t *testing.T) {
	boardID := boardtest.ID(t, 1)
	by := mustOperatorID(t, 11)
	first := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 2, 0, "warp", ""), boardtest.Tile(t, 0, 2, "warp", "")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 2, 0)},
		boardtest.Pair(t, 2, 0, 0, 2))
	second := boardtest.Layout(t, boardtest.Size(t, 2, 2),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "multi")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0)})

	state := registeredBoard(t, boardID).
		Evolve(7, layoutChanged(t, boardID, board.EmptyLayout(boardtest.Size(t, 8, 8)), first, by)).
		Evolve(8, layoutChanged(t, boardID, first, second, by))

	require.Equal(t, []readmodel.BoardTile{
		{X: 0, Y: 0, Kind: readmodel.BoardTileKindBase},
		{X: 1, Y: 0, Kind: readmodel.BoardTileKindLand, Element: readmodel.BoardTileElementMulti},
	}, state.Metadata.Tiles)
	require.Equal(t, []readmodel.BoardConnection{{A: readmodel.NewBoardPosition(0, 0), B: readmodel.NewBoardPosition(1, 0)}}, state.Metadata.Connections)
	require.Equal(t, []readmodel.BoardPair{}, state.Metadata.Pairs)
	require.Equal(t, 2, state.Metadata.Width)
	require.Equal(t, 2, state.Metadata.Height)
}

// 差分を当てるたびに、置いてあるマス全体から数え直し、公開できない理由を計算し直す
func TestBoard_LayoutChangeRecountsTilesAndRecomputesPublishProblems(t *testing.T) {
	boardID := boardtest.ID(t, 1)
	by := mustOperatorID(t, 11)
	size := boardtest.Size(t, 4, 2)
	unpaired := boardtest.Layout(t, size,
		[]board.Tile{
			boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "checkpoint", ""), boardtest.Tile(t, 2, 0, "land", "fire"),
			boardtest.Tile(t, 3, 0, "land", "water"), boardtest.Tile(t, 0, 1, "bridge", ""), boardtest.Tile(t, 1, 1, "bridge", ""),
			boardtest.Tile(t, 3, 1, "card_shop", ""),
		},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 0, 0, 0, 1), boardtest.Connection(t, 1, 0, 2, 0)})
	paired := boardtest.Layout(t, size, unpaired.Tiles(), unpaired.Connections(), boardtest.Pair(t, 0, 1, 1, 1))

	first := registeredBoard(t, boardID).Evolve(7, layoutChanged(t, boardID, board.EmptyLayout(boardtest.Size(t, 8, 8)), unpaired, by))
	second := first.Evolve(8, layoutChanged(t, boardID, unpaired, paired, by))

	require.Equal(t, readmodel.BoardTileCounts{Land: 2, Base: 1, Checkpoint: 1, Fire: 1, Water: 1, Bridge: 2, CardShop: 1}, first.Metadata.TileCounts)
	require.Equal(t, []readmodel.BoardPublishProblem{
		{Kind: readmodel.BoardPublishProblemUnreachableTiles, Positions: []readmodel.BoardPosition{readmodel.NewBoardPosition(3, 0), readmodel.NewBoardPosition(1, 1), readmodel.NewBoardPosition(3, 1)}},
		{Kind: readmodel.BoardPublishProblemUnpairedTiles, Positions: []readmodel.BoardPosition{readmodel.NewBoardPosition(0, 1), readmodel.NewBoardPosition(1, 1)}},
	}, first.Metadata.PublishProblems)
	require.Equal(t, []readmodel.BoardPair{{A: readmodel.NewBoardPosition(0, 1), B: readmodel.NewBoardPosition(1, 1)}}, second.Metadata.Pairs)
	require.Equal(t, []readmodel.BoardPublishProblem{
		{Kind: readmodel.BoardPublishProblemUnreachableTiles, Positions: []readmodel.BoardPosition{readmodel.NewBoardPosition(3, 0), readmodel.NewBoardPosition(3, 1)}},
	}, second.Metadata.PublishProblems)
}

// 前の状態のマスの並びは書き換えない（同じ行から作り直す投影が、前の値を壊さないため）
func TestBoard_LayoutChangeDoesNotChangeTheGivenState(t *testing.T) {
	boardID := boardtest.ID(t, 1)
	by := mustOperatorID(t, 11)
	placed := boardtest.Layout(t, boardtest.Size(t, 3, 3), []board.Tile{boardtest.Tile(t, 0, 0, "base", "")}, nil)
	before := registeredBoard(t, boardID).Evolve(7, layoutChanged(t, boardID, board.EmptyLayout(boardtest.Size(t, 8, 8)), placed, by))

	after := before.Evolve(8, layoutChanged(t, boardID, placed, board.EmptyLayout(boardtest.Size(t, 3, 3)), by))

	require.Len(t, before.Metadata.Tiles, 1)
	require.Empty(t, after.Metadata.Tiles)
}

func TestBoard_DeletedMarksRowDeleted(t *testing.T) {
	boardID := boardtest.ID(t, 1)

	state := registeredBoard(t, boardID).Evolve(9, &board.DeletedEvent{
		EventMeta: domain.NewEventMeta(boardChangedAt), BoardID: boardID, Name: boardtest.Name(t, "草原"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

func TestBoard_IgnoresEventsOfOtherResources(t *testing.T) {
	state := readmodel.Board{}.Evolve(5, &presetdeck.NameChangedEvent{
		EventMeta: domain.NewEventMeta(boardRegisteredAt), PreviousName: presetdecktest.Name(t, "Old"),
		Name: presetdecktest.Name(t, "Starter"), PresetDeckID: presetdecktest.ID(t, 1), ChangedByOperatorID: mustOperatorID(t, 10),
	})

	require.Equal(t, readmodel.Board{}, state)
}

// 名前「草原」で登録した 8×8 の行（revision は 6）
func registeredBoard(t *testing.T, boardID board.ID) readmodel.Board {
	t.Helper()
	return readmodel.Board{}.
		Evolve(6, &board.RegisteredEvent{
			EventMeta: domain.NewEventMeta(boardRegisteredAt), BoardID: boardID, PublicID: uuid.New(), Name: boardtest.Name(t, "草原"),
			Width: boardtest.Width(t, 8), Height: boardtest.Height(t, 8), DefaultRules: board.InitialDefaultRules(), RegisteredByOperatorID: mustOperatorID(t, 10),
		})
}

// 前と後のレイアウトの差分のイベントを、domain の Decide で作る（差分の作り方を書き写さないため）
func layoutChanged(t *testing.T, boardID board.ID, before, after board.Layout, by operator.ID) *board.LayoutChangedEvent {
	t.Helper()
	command := board.ChangeLayoutCommand{BoardID: boardID, Layout: after, ChangedByOperatorID: by}
	draft := board.Registered{}
	state := board.ChangeLayoutState{Lifecycle: draft, Layout: before}
	events, err := command.Decide(state, boardChangedAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	changed, ok := events[0].(*board.LayoutChangedEvent)
	require.True(t, ok)
	return changed
}
