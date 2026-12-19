package repository_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/aarondl/sqlboiler/v4/boil"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

type starterSetFixture struct {
	ctx                  context.Context
	starterSets          domain.Identifier[starterset.ID]
	presetDecks          domain.Identifier[presetdeck.ID]
	boards               domain.Identifier[board.ID]
	npcAvatars           domain.Identifier[npcavatar.ID]
	writer               *repository.StarterSetWriter
	reader               *repository.StarterSetReader
	registeredBy         operator.ID
	registeredByPublicID uuid.UUID
}

func newStarterSetFixture(t *testing.T) starterSetFixture {
	t.Helper()
	ctx := rdbtest.Tx(t)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	operators := identifier.New(registry, operator.NewID)
	registeredBy, registeredByPublicID, err := operators.Issue(ctx)
	require.NoError(t, err)
	starterSets := identifier.New(registry, starterset.NewID)
	presetDecks := identifier.New(registry, presetdeck.NewID)
	boards := identifier.New(registry, board.NewID)
	npcAvatars := identifier.New(registry, npcavatar.NewID)
	return starterSetFixture{
		ctx: ctx, starterSets: starterSets, presetDecks: presetDecks, boards: boards, npcAvatars: npcAvatars,
		writer: repository.NewStarterSetWriter(starterSets, presetDecks, boards, npcAvatars, operators), reader: repository.NewStarterSetReader(),
		registeredBy: registeredBy, registeredByPublicID: registeredByPublicID,
	}
}

// 公開 ID だけの使用可・未公開の行（内部 ID で読み直さないもの）。割り当ては空
func (f starterSetFixture) starterSet(sortName, name string) readmodel.StarterSet {
	id := uuid.New()
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	metadata := readmodel.StarterSetMetadata{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 3, RegisteredAt: at, UpdatedAt: at}
	return readmodel.StarterSet{
		StarterSetID: id, SortName: sortName, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Metadata: metadata,
		RegisteredBy: f.registeredBy, UpdatedBy: f.registeredBy,
	}
}

func (f starterSetFixture) put(t *testing.T, sortName, name string, publication readmodel.Publication) readmodel.StarterSet {
	t.Helper()
	state := f.starterSet(sortName, name)
	state.Publication, state.Metadata.Publication = publication, publication
	require.NoError(t, f.writer.Upsert(f.ctx, state))
	return state
}

func (f starterSetFixture) list(t *testing.T, condition query.ListStarterSetsCondition) []string {
	t.Helper()
	rows, err := f.reader.List(f.ctx, condition)
	require.NoError(t, err)
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.StarterSet.Name
	}
	return names
}

func issue[I domain.ID](t *testing.T, ctx context.Context, identifier domain.Identifier[I]) (I, uuid.UUID) {
	t.Helper()
	id, publicID, err := identifier.Issue(ctx)
	require.NoError(t, err)
	return id, publicID
}

// 投影が次のイベントを当てられるよう、書いた状態（割り当ての順を含む）を内部 ID でそのまま読み直せる
func TestStarterSetWriter_GetReturnsUpsertedStarterSetByInternalID(t *testing.T) {
	f := newStarterSetFixture(t)
	starterSetID, publicID := issue(t, f.ctx, f.starterSets)
	firstDeck, _ := issue(t, f.ctx, f.presetDecks)
	secondDeck, _ := issue(t, f.ctx, f.presetDecks)
	boardID, _ := issue(t, f.ctx, f.boards)
	npcAvatarID, _ := issue(t, f.ctx, f.npcAvatars)
	state := f.starterSet("starter", "Starter")
	state.StarterSetID, state.Metadata.ID = publicID, publicID
	state.PresetDeckIDs = []presetdeck.ID{secondDeck, firstDeck}
	state.BoardIDs = []board.ID{boardID}
	state.NPCAvatarIDs = []npcavatar.ID{npcAvatarID}
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	got, err := f.writer.Get(f.ctx, starterSetID)

	require.NoError(t, err)
	require.Equal(t, state, got)
}

func TestStarterSetWriter_GetRejectsStarterSetNotProjected(t *testing.T) {
	f := newStarterSetFixture(t)
	starterSetID, _ := issue(t, f.ctx, f.starterSets)

	_, getErr := f.writer.Get(f.ctx, starterSetID)

	require.ErrorIs(t, getErr, repository.ErrStarterSetNotProjected)
}

// 割り当ては割り当てた順のまま公開 ID で返し、空の割り当ては空の一覧で返す
func TestStarterSetReader_GetReturnsAssignmentsInOrder(t *testing.T) {
	f := newStarterSetFixture(t)
	firstDeck, firstDeckPublicID := issue(t, f.ctx, f.presetDecks)
	secondDeck, secondDeckPublicID := issue(t, f.ctx, f.presetDecks)
	boardID, boardPublicID := issue(t, f.ctx, f.boards)
	state := f.starterSet("starter", "Ｓtarter")
	state.Publication, state.Metadata.Publication = readmodel.PublicationPublished, readmodel.PublicationPublished
	state.PresetDeckIDs = []presetdeck.ID{secondDeck, firstDeck}
	state.BoardIDs = []board.ID{boardID}
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	got, err := f.reader.Get(f.ctx, state.StarterSetID)

	require.NoError(t, err)
	require.Equal(t, query.StarterSet{
		ID: state.StarterSetID, Name: "Ｓtarter", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationPublished,
		UnlockPresetDecks: []uuid.UUID{secondDeckPublicID, firstDeckPublicID}, UnlockBoards: []uuid.UUID{boardPublicID}, UnlockNPCAvatars: []uuid.UUID{},
		Revision: 3, RegisteredAt: state.Metadata.RegisteredAt, UpdatedAt: state.Metadata.UpdatedAt,
		RegisteredBy: f.registeredByPublicID, UpdatedBy: f.registeredByPublicID,
	}, got)
}

// 空にせず読み出しの誤りにする（割り当てを足す前に投影した行を、割り当てが無いものとして出さないため）
func TestStarterSetReader_GetRejectsMissingAssignments(t *testing.T) {
	f := newStarterSetFixture(t)
	state := f.starterSet("starter", "Starter")
	raw, err := json.Marshal(map[string]any{"id": state.StarterSetID, "name": "Starter", "availability": "available", "publication": "unpublished", "revision": 3})
	require.NoError(t, err)
	exec, err := rdb.GetExecutor(f.ctx)
	require.NoError(t, err)
	row := &models.StarterSet{StarterSetID: state.StarterSetID.String(), SortName: "starter", Availability: "available", Publication: "unpublished", Metadata: raw}
	require.NoError(t, row.Insert(f.ctx, exec, boil.Infer()))

	_, getErr := f.reader.Get(f.ctx, state.StarterSetID)

	require.ErrorContains(t, getErr, "no grant decks, unlock boards or unlock npc avatars")
}

// 消した行は読めない。もう一度消してもエラーにしない
func TestStarterSetWriter_DeleteRemovesRow(t *testing.T) {
	f := newStarterSetFixture(t)
	state := f.put(t, "starter", "Starter", readmodel.PublicationUnpublished)

	require.NoError(t, f.writer.Delete(f.ctx, state))
	require.NoError(t, f.writer.Delete(f.ctx, state))

	_, err := f.reader.Get(f.ctx, state.StarterSetID)
	require.ErrorIs(t, err, query.ErrStarterSetNotFound)
}

func TestStarterSetReader_ListsInSortNameOrderAndContinuesAfterCursor(t *testing.T) {
	f := newStarterSetFixture(t)
	f.put(t, "c", "C", readmodel.PublicationUnpublished)
	second := f.put(t, "b", "B", readmodel.PublicationUnpublished)
	f.put(t, "a", "A", readmodel.PublicationUnpublished)
	after := query.StarterSetListCursor{SortName: second.SortName, StarterSetID: second.StarterSetID}

	require.Equal(t, []string{"A", "B", "C"}, f.list(t, query.ListStarterSetsCondition{Limit: 10}))
	require.Equal(t, []string{"A"}, f.list(t, query.ListStarterSetsCondition{Limit: 1}))
	require.Equal(t, []string{"C"}, f.list(t, query.ListStarterSetsCondition{After: &after, Limit: 10}))
}

func TestStarterSetReader_FiltersByPublicationsAndAvailabilitiesAndNameContainsLiterally(t *testing.T) {
	f := newStarterSetFixture(t)
	f.put(t, "50%off", "50%off", readmodel.PublicationUnpublished)
	f.put(t, "50xoff", "50xoff", readmodel.PublicationPublished)
	f.put(t, "a_b", "a_b", readmodel.PublicationChanged)

	require.Equal(t, []string{"50xoff", "a_b"}, f.list(t, query.ListStarterSetsCondition{
		Publications: []readmodel.Publication{readmodel.PublicationPublished, readmodel.PublicationChanged}, Limit: 10,
	}))
	unavailable := f.starterSet("unavailable", "unavailable")
	unavailable.Availability, unavailable.Metadata.Availability = readmodel.AvailabilityUnavailable, readmodel.AvailabilityUnavailable
	require.NoError(t, f.writer.Upsert(f.ctx, unavailable))
	require.Equal(t, []string{"unavailable"}, f.list(t, query.ListStarterSetsCondition{
		Availabilities: []readmodel.Availability{readmodel.AvailabilityUnavailable}, Limit: 10,
	}))
	require.Equal(t, []string{"50%off"}, f.list(t, query.ListStarterSetsCondition{NameContains: "50%", Limit: 10}))
}
