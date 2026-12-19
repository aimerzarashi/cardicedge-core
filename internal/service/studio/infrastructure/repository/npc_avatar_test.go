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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

type npcAvatarFixture struct {
	ctx                  context.Context
	npcAvatars           domain.Identifier[npcavatar.ID]
	npcDecks             domain.Identifier[npcdeck.ID]
	npcMindsets          domain.Identifier[npcmindset.ID]
	writer               *repository.NPCAvatarWriter
	reader               *repository.NPCAvatarReader
	registeredBy         operator.ID
	registeredByPublicID uuid.UUID
}

func newNPCAvatarFixture(t *testing.T) npcAvatarFixture {
	t.Helper()
	ctx := rdbtest.Tx(t)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	operators := identifier.New(registry, operator.NewID)
	registeredBy, registeredByPublicID, err := operators.Issue(ctx)
	require.NoError(t, err)
	npcAvatars := identifier.New(registry, npcavatar.NewID)
	npcDecks := identifier.New(registry, npcdeck.NewID)
	npcMindsets := identifier.New(registry, npcmindset.NewID)
	return npcAvatarFixture{
		ctx: ctx, npcAvatars: npcAvatars, npcDecks: npcDecks, npcMindsets: npcMindsets,
		writer: repository.NewNPCAvatarWriter(npcAvatars, npcDecks, npcMindsets, operators), reader: repository.NewNPCAvatarReader(),
		registeredBy: registeredBy, registeredByPublicID: registeredByPublicID,
	}
}

// 公開 ID だけの使用可・未公開の行（内部 ID で読み直さないもの）。割り当ては空
func (f npcAvatarFixture) npcAvatar(sortName, name string) readmodel.NPCAvatar {
	id := uuid.New()
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	metadata := readmodel.NPCAvatarMetadata{ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 3, RegisteredAt: at, UpdatedAt: at}
	return readmodel.NPCAvatar{
		NPCAvatarID: id, SortName: sortName, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Metadata: metadata,
		RegisteredBy: f.registeredBy, UpdatedBy: f.registeredBy,
	}
}

func (f npcAvatarFixture) put(t *testing.T, sortName, name string, publication readmodel.Publication) readmodel.NPCAvatar {
	t.Helper()
	state := f.npcAvatar(sortName, name)
	state.Publication, state.Metadata.Publication = publication, publication
	require.NoError(t, f.writer.Upsert(f.ctx, state))
	return state
}

func (f npcAvatarFixture) list(t *testing.T, condition query.ListNPCAvatarsCondition) []string {
	t.Helper()
	rows, err := f.reader.List(f.ctx, condition)
	require.NoError(t, err)
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.NPCAvatar.Name
	}
	return names
}

func (f npcAvatarFixture) issueNPCDeck(t *testing.T) (npcdeck.ID, uuid.UUID) {
	t.Helper()
	id, publicID, err := f.npcDecks.Issue(f.ctx)
	require.NoError(t, err)
	return id, publicID
}

func (f npcAvatarFixture) issueNPCMindset(t *testing.T) (npcmindset.ID, uuid.UUID) {
	t.Helper()
	id, publicID, err := f.npcMindsets.Issue(f.ctx)
	require.NoError(t, err)
	return id, publicID
}

// 投影が次のイベントを当てられるよう、書いた状態（割り当ての順を含む）を内部 ID でそのまま読み直せる
func TestNPCAvatarWriter_GetReturnsUpsertedNPCAvatarByInternalID(t *testing.T) {
	f := newNPCAvatarFixture(t)
	npcAvatarID, publicID, err := f.npcAvatars.Issue(f.ctx)
	require.NoError(t, err)
	firstDeck, _ := f.issueNPCDeck(t)
	secondDeck, _ := f.issueNPCDeck(t)
	mindset, _ := f.issueNPCMindset(t)
	state := f.npcAvatar("gorigan", "Gorigan")
	state.NPCAvatarID, state.Metadata.ID = publicID, publicID
	state.NPCDeckIDs = []npcdeck.ID{secondDeck, firstDeck}
	state.NPCMindsetIDs = []npcmindset.ID{mindset}
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	got, err := f.writer.Get(f.ctx, npcAvatarID)

	require.NoError(t, err)
	require.Equal(t, state, got)
}

func TestNPCAvatarWriter_GetRejectsNPCAvatarNotProjected(t *testing.T) {
	f := newNPCAvatarFixture(t)
	npcAvatarID, _, err := f.npcAvatars.Issue(f.ctx)
	require.NoError(t, err)

	_, getErr := f.writer.Get(f.ctx, npcAvatarID)

	require.ErrorIs(t, getErr, repository.ErrNPCAvatarNotProjected)
}

// 割り当ては割り当てた順のまま公開 ID で返し、空の割り当ては空の一覧で返す
func TestNPCAvatarReader_GetReturnsAssignmentsInOrder(t *testing.T) {
	f := newNPCAvatarFixture(t)
	firstDeck, firstDeckPublicID := f.issueNPCDeck(t)
	secondDeck, secondDeckPublicID := f.issueNPCDeck(t)
	state := f.npcAvatar("gorigan", "Ｇorigan")
	state.Publication, state.Metadata.Publication = readmodel.PublicationPublished, readmodel.PublicationPublished
	state.NPCDeckIDs = []npcdeck.ID{secondDeck, firstDeck}
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	got, err := f.reader.Get(f.ctx, state.NPCAvatarID)

	require.NoError(t, err)
	require.Equal(t, query.NPCAvatar{
		ID: state.NPCAvatarID, Name: "Ｇorigan", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationPublished,
		Decks: []uuid.UUID{secondDeckPublicID, firstDeckPublicID}, Mindsets: []uuid.UUID{},
		Revision: 3, RegisteredAt: state.Metadata.RegisteredAt, UpdatedAt: state.Metadata.UpdatedAt,
		RegisteredBy: f.registeredByPublicID, UpdatedBy: f.registeredByPublicID,
	}, got)
}

// 空にせず読み出しの誤りにする（割り当てを足す前に投影した行を、割り当てが無いものとして出さないため）
func TestNPCAvatarReader_GetRejectsMissingAssignments(t *testing.T) {
	f := newNPCAvatarFixture(t)
	state := f.npcAvatar("gorigan", "Gorigan")
	raw, err := json.Marshal(map[string]any{"id": state.NPCAvatarID, "name": "Gorigan", "availability": "available", "publication": "unpublished", "revision": 3})
	require.NoError(t, err)
	exec, err := rdb.GetExecutor(f.ctx)
	require.NoError(t, err)
	row := &models.NPCAvatar{NPCAvatarID: state.NPCAvatarID.String(), SortName: "gorigan", Availability: "available", Publication: "unpublished", Metadata: raw}
	require.NoError(t, row.Insert(f.ctx, exec, boil.Infer()))

	_, getErr := f.reader.Get(f.ctx, state.NPCAvatarID)

	require.ErrorContains(t, getErr, "no decks or mindsets")
}

// 消した行は読めない。もう一度消してもエラーにしない
func TestNPCAvatarWriter_DeleteRemovesRow(t *testing.T) {
	f := newNPCAvatarFixture(t)
	state := f.put(t, "gorigan", "Gorigan", readmodel.PublicationUnpublished)

	require.NoError(t, f.writer.Delete(f.ctx, state))
	require.NoError(t, f.writer.Delete(f.ctx, state))

	_, err := f.reader.Get(f.ctx, state.NPCAvatarID)
	require.ErrorIs(t, err, query.ErrNPCAvatarNotFound)
}

func TestNPCAvatarReader_ListsInSortNameOrderAndContinuesAfterCursor(t *testing.T) {
	f := newNPCAvatarFixture(t)
	f.put(t, "c", "C", readmodel.PublicationUnpublished)
	second := f.put(t, "b", "B", readmodel.PublicationUnpublished)
	f.put(t, "a", "A", readmodel.PublicationUnpublished)
	after := query.NPCAvatarListCursor{SortName: second.SortName, NPCAvatarID: second.NPCAvatarID}

	require.Equal(t, []string{"A", "B", "C"}, f.list(t, query.ListNPCAvatarsCondition{Limit: 10}))
	require.Equal(t, []string{"A"}, f.list(t, query.ListNPCAvatarsCondition{Limit: 1}))
	require.Equal(t, []string{"C"}, f.list(t, query.ListNPCAvatarsCondition{After: &after, Limit: 10}))
}

func TestNPCAvatarReader_FiltersByPublicationsAndAvailabilitiesAndNameContainsLiterally(t *testing.T) {
	f := newNPCAvatarFixture(t)
	f.put(t, "50%off", "50%off", readmodel.PublicationUnpublished)
	f.put(t, "50xoff", "50xoff", readmodel.PublicationPublished)
	f.put(t, "a_b", "a_b", readmodel.PublicationChanged)

	require.Equal(t, []string{"50xoff", "a_b"}, f.list(t, query.ListNPCAvatarsCondition{
		Publications: []readmodel.Publication{readmodel.PublicationPublished, readmodel.PublicationChanged}, Limit: 10,
	}))
	unavailable := f.npcAvatar("unavailable", "unavailable")
	unavailable.Availability, unavailable.Metadata.Availability = readmodel.AvailabilityUnavailable, readmodel.AvailabilityUnavailable
	require.NoError(t, f.writer.Upsert(f.ctx, unavailable))
	require.Equal(t, []string{"unavailable"}, f.list(t, query.ListNPCAvatarsCondition{
		Availabilities: []readmodel.Availability{readmodel.AvailabilityUnavailable}, Limit: 10,
	}))
	require.Equal(t, []string{"50%off"}, f.list(t, query.ListNPCAvatarsCondition{NameContains: "50%", Limit: 10}))
}
