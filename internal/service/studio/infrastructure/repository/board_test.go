package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

type boardFixture struct {
	ctx                  context.Context
	boards               domain.Identifier[board.ID]
	writer               *repository.BoardWriter
	reader               *repository.BoardReader
	registeredBy         operator.ID
	registeredByPublicID uuid.UUID
}

func newBoardFixture(t *testing.T) boardFixture {
	t.Helper()
	ctx := rdbtest.Tx(t)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	operators := identifier.New(registry, operator.NewID)
	registeredBy, registeredByPublicID, err := operators.Issue(ctx)
	require.NoError(t, err)
	boards := identifier.New(registry, board.NewID)
	return boardFixture{
		ctx: ctx, boards: boards, writer: repository.NewBoardWriter(boards, operators), reader: repository.NewBoardReader(),
		registeredBy: registeredBy, registeredByPublicID: registeredByPublicID,
	}
}

// 公開 ID だけの、マスを 2 つ置いた使用可・未公開の行（内部 ID で読み直さないもの）
func (f boardFixture) board(sortName, name string) readmodel.Board {
	id := uuid.New()
	at := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	rules := readmodel.BoardDefaultRules{TargetMagic: 8000, RoundLimit: 30, DiceMin: 1, DiceMax: 6, BaseLandValue: 100}
	counts := readmodel.BoardTileCounts{Land: 1, Base: 1, Fire: 1}
	metadata := readmodel.BoardMetadata{
		ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 3, Width: 2, Height: 1,
		Tiles: []readmodel.BoardTile{
			{X: 0, Y: 0, Kind: readmodel.BoardTileKindBase}, {X: 1, Y: 0, Kind: readmodel.BoardTileKindLand, Element: readmodel.BoardTileElementFire},
		},
		Connections:  []readmodel.BoardConnection{{A: readmodel.NewBoardPosition(0, 0), B: readmodel.NewBoardPosition(1, 0)}},
		Pairs:        []readmodel.BoardPair{},
		DefaultRules: rules,
		TileCounts:   counts,
		PublishProblems: []readmodel.BoardPublishProblem{
			{Kind: readmodel.BoardPublishProblemNoCheckpoint, Positions: []readmodel.BoardPosition{}},
		},
		RegisteredAt: at, UpdatedAt: at,
	}
	return readmodel.Board{
		BoardID: id, SortName: sortName, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Metadata: metadata,
		RegisteredBy: f.registeredBy, UpdatedBy: f.registeredBy,
	}
}

func (f boardFixture) put(t *testing.T, sortName, name string, publication readmodel.Publication) readmodel.Board {
	t.Helper()
	state := f.board(sortName, name)
	state.Publication, state.Metadata.Publication = publication, publication
	require.NoError(t, f.writer.Upsert(f.ctx, state))
	return state
}

func (f boardFixture) list(t *testing.T, condition query.ListBoardsCondition) []string {
	t.Helper()
	rows, err := f.reader.List(f.ctx, condition)
	require.NoError(t, err)
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.Board.Name
	}
	return names
}

// 投影が次のイベントを当てられるよう、書いた状態を内部 ID でそのまま読み直せる
func TestBoardWriter_GetReturnsUpsertedBoardByInternalID(t *testing.T) {
	f := newBoardFixture(t)
	boardID, publicID, err := f.boards.Issue(f.ctx)
	require.NoError(t, err)
	state := f.board("fire", "Fire")
	state.BoardID, state.Metadata.ID = publicID, publicID
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	got, err := f.writer.Get(f.ctx, boardID)

	require.NoError(t, err)
	require.Equal(t, state, got)
}

func TestBoardWriter_GetRejectsBoardNotProjected(t *testing.T) {
	f := newBoardFixture(t)
	boardID, _, err := f.boards.Issue(f.ctx)
	require.NoError(t, err)

	_, getErr := f.writer.Get(f.ctx, boardID)

	require.ErrorIs(t, getErr, repository.ErrBoardNotProjected)
}

func TestBoardReader_GetReturnsDisplayValues(t *testing.T) {
	f := newBoardFixture(t)
	state := f.put(t, "fire", "Ｆire", readmodel.PublicationPublished)

	got, err := f.reader.Get(f.ctx, state.BoardID)

	require.NoError(t, err)
	require.Equal(t, query.Board{
		ID: state.BoardID, Name: "Ｆire", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationPublished, Width: 2, Height: 1,
		Tiles: state.Metadata.Tiles, Connections: state.Metadata.Connections, Pairs: state.Metadata.Pairs,
		DefaultRules: state.Metadata.DefaultRules, TileCounts: state.Metadata.TileCounts, PublishProblems: state.Metadata.PublishProblems,
		Revision: 3, RegisteredAt: state.Metadata.RegisteredAt, UpdatedAt: state.Metadata.UpdatedAt,
		RegisteredBy: f.registeredByPublicID, UpdatedBy: f.registeredByPublicID,
	}, got)
}

// 消した行は読めない。もう一度消してもエラーにしない
func TestBoardWriter_DeleteRemovesRow(t *testing.T) {
	f := newBoardFixture(t)
	state := f.put(t, "fire", "Fire", readmodel.PublicationUnpublished)

	require.NoError(t, f.writer.Delete(f.ctx, state))
	require.NoError(t, f.writer.Delete(f.ctx, state))

	_, err := f.reader.Get(f.ctx, state.BoardID)
	require.ErrorIs(t, err, query.ErrBoardNotFound)
}

func TestBoardReader_ListsInSortNameOrderAndContinuesAfterCursor(t *testing.T) {
	f := newBoardFixture(t)
	f.put(t, "c", "C", readmodel.PublicationUnpublished)
	second := f.put(t, "b", "B", readmodel.PublicationUnpublished)
	f.put(t, "a", "A", readmodel.PublicationUnpublished)
	after := query.BoardListCursor{SortName: second.SortName, BoardID: second.BoardID}

	require.Equal(t, []string{"A", "B", "C"}, f.list(t, query.ListBoardsCondition{Limit: 10}))
	require.Equal(t, []string{"A"}, f.list(t, query.ListBoardsCondition{Limit: 1}))
	require.Equal(t, []string{"C"}, f.list(t, query.ListBoardsCondition{After: &after, Limit: 10}))
}

func TestBoardReader_FiltersByPublicationsAndAvailabilitiesAndNameContainsLiterally(t *testing.T) {
	f := newBoardFixture(t)
	f.put(t, "50%off", "50%off", readmodel.PublicationUnpublished)
	f.put(t, "50xoff", "50xoff", readmodel.PublicationPublished)
	f.put(t, "a_b", "a_b", readmodel.PublicationChanged)

	require.Equal(t, []string{"50xoff", "a_b"}, f.list(t, query.ListBoardsCondition{
		Publications: []readmodel.Publication{readmodel.PublicationPublished, readmodel.PublicationChanged}, Limit: 10,
	}))
	unavailable := f.board("unavailable", "unavailable")
	unavailable.Availability, unavailable.Metadata.Availability = readmodel.AvailabilityUnavailable, readmodel.AvailabilityUnavailable
	require.NoError(t, f.writer.Upsert(f.ctx, unavailable))
	require.Equal(t, []string{"unavailable"}, f.list(t, query.ListBoardsCondition{
		Availabilities: []readmodel.Availability{readmodel.AvailabilityUnavailable}, Limit: 10,
	}))
	require.Equal(t, []string{"50%off"}, f.list(t, query.ListBoardsCondition{NameContains: "50%", Limit: 10}))
}
