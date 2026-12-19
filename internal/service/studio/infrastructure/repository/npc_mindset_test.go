package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
)

type npcMindsetFixture struct {
	ctx                  context.Context
	npcMindsets          domain.Identifier[npcmindset.ID]
	writer               *repository.NPCMindsetWriter
	reader               *repository.NPCMindsetReader
	registeredBy         operator.ID
	registeredByPublicID uuid.UUID
}

func newNPCMindsetFixture(t *testing.T) npcMindsetFixture {
	t.Helper()
	ctx := rdbtest.Tx(t)
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	operators := identifier.New(registry, operator.NewID)
	registeredBy, registeredByPublicID, err := operators.Issue(ctx)
	require.NoError(t, err)
	npcMindsets := identifier.New(registry, npcmindset.NewID)
	return npcMindsetFixture{
		ctx: ctx, npcMindsets: npcMindsets, writer: repository.NewNPCMindsetWriter(npcMindsets, operators), reader: repository.NewNPCMindsetReader(),
		registeredBy: registeredBy, registeredByPublicID: registeredByPublicID,
	}
}

// 公開 ID だけの使用可・未公開の行（内部 ID で読み直さないもの）。重みは種類・基準の定義の順に 1, 2, 3 …
func (f npcMindsetFixture) npcMindset(sortName, name string) readmodel.NPCMindset {
	id := uuid.New()
	at := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	actionWeights := map[matchaction.Action]int{}
	for i, action := range matchaction.Actions() {
		actionWeights[action] = i + 1
	}
	criterionWeights := map[npcmindset.Criterion]int{}
	for i, criterion := range npcmindset.Criteria() {
		criterionWeights[criterion] = i + 1
	}
	metadata := readmodel.NPCMindsetMetadata{
		ID: id, Name: name, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 3,
		ActionWeights: actionWeights, CriterionWeights: criterionWeights,
		RegisteredAt: at, UpdatedAt: at,
	}
	return readmodel.NPCMindset{
		NPCMindsetID: id, SortName: sortName, Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Metadata: metadata,
		RegisteredBy: f.registeredBy, UpdatedBy: f.registeredBy,
	}
}

func (f npcMindsetFixture) put(t *testing.T, sortName, name string, publication readmodel.Publication) readmodel.NPCMindset {
	t.Helper()
	state := f.npcMindset(sortName, name)
	state.Publication, state.Metadata.Publication = publication, publication
	require.NoError(t, f.writer.Upsert(f.ctx, state))
	return state
}

func (f npcMindsetFixture) list(t *testing.T, condition query.ListNPCMindsetsCondition) []string {
	t.Helper()
	rows, err := f.reader.List(f.ctx, condition)
	require.NoError(t, err)
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.NPCMindset.Name
	}
	return names
}

// 投影が次のイベントを当てられるよう、書いた状態を内部 ID でそのまま読み直せる
func TestNPCMindsetWriter_GetReturnsUpsertedNPCMindsetByInternalID(t *testing.T) {
	f := newNPCMindsetFixture(t)
	npcMindsetID, publicID, err := f.npcMindsets.Issue(f.ctx)
	require.NoError(t, err)
	state := f.npcMindset("balance", "Balance")
	state.NPCMindsetID, state.Metadata.ID = publicID, publicID
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	got, err := f.writer.Get(f.ctx, npcMindsetID)

	require.NoError(t, err)
	require.Equal(t, state, got)
}

func TestNPCMindsetWriter_GetRejectsNPCMindsetNotProjected(t *testing.T) {
	f := newNPCMindsetFixture(t)
	npcMindsetID, _, err := f.npcMindsets.Issue(f.ctx)
	require.NoError(t, err)

	_, getErr := f.writer.Get(f.ctx, npcMindsetID)

	require.ErrorIs(t, getErr, repository.ErrNPCMindsetNotProjected)
}

// 重みは種類・基準の定義の順に並べて返す
func TestNPCMindsetReader_GetReturnsWeightsInDefinitionOrder(t *testing.T) {
	f := newNPCMindsetFixture(t)
	state := f.put(t, "balance", "Ｂalance", readmodel.PublicationPublished)
	actionWeights := make([]query.NPCMindsetActionWeight, 0, len(matchaction.Actions()))
	for i, action := range matchaction.Actions() {
		actionWeights = append(actionWeights, query.NPCMindsetActionWeight{Action: string(action), Weight: i + 1})
	}
	criterionWeights := make([]query.NPCMindsetCriterionWeight, 0, len(npcmindset.Criteria()))
	for i, criterion := range npcmindset.Criteria() {
		criterionWeights = append(criterionWeights, query.NPCMindsetCriterionWeight{Criterion: string(criterion), Weight: i + 1})
	}

	got, err := f.reader.Get(f.ctx, state.NPCMindsetID)

	require.NoError(t, err)
	require.Equal(t, query.NPCMindset{
		ID: state.NPCMindsetID, Name: "Ｂalance", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationPublished,
		ActionWeights: actionWeights, CriterionWeights: criterionWeights,
		Revision: 3, RegisteredAt: state.Metadata.RegisteredAt, UpdatedAt: state.Metadata.UpdatedAt,
		RegisteredBy: f.registeredByPublicID, UpdatedBy: f.registeredByPublicID,
	}, got)
}

// 0 や空にせず読み出しの誤りにする（重みの無い思考パターンを画面に出さないため）
func TestNPCMindsetReader_GetRejectsMissingWeight(t *testing.T) {
	f := newNPCMindsetFixture(t)
	state := f.npcMindset("balance", "Balance")
	delete(state.Metadata.CriterionWeights, npcmindset.Criteria()[0])
	require.NoError(t, f.writer.Upsert(f.ctx, state))

	_, err := f.reader.Get(f.ctx, state.NPCMindsetID)

	require.ErrorContains(t, err, "no weight of criterion")
}

// 消した行は読めない。もう一度消してもエラーにしない
func TestNPCMindsetWriter_DeleteRemovesRow(t *testing.T) {
	f := newNPCMindsetFixture(t)
	state := f.put(t, "balance", "Balance", readmodel.PublicationUnpublished)

	require.NoError(t, f.writer.Delete(f.ctx, state))
	require.NoError(t, f.writer.Delete(f.ctx, state))

	_, err := f.reader.Get(f.ctx, state.NPCMindsetID)
	require.ErrorIs(t, err, query.ErrNPCMindsetNotFound)
}

func TestNPCMindsetReader_ListsInSortNameOrderAndContinuesAfterCursor(t *testing.T) {
	f := newNPCMindsetFixture(t)
	f.put(t, "c", "C", readmodel.PublicationUnpublished)
	second := f.put(t, "b", "B", readmodel.PublicationUnpublished)
	f.put(t, "a", "A", readmodel.PublicationUnpublished)
	after := query.NPCMindsetListCursor{SortName: second.SortName, NPCMindsetID: second.NPCMindsetID}

	require.Equal(t, []string{"A", "B", "C"}, f.list(t, query.ListNPCMindsetsCondition{Limit: 10}))
	require.Equal(t, []string{"A"}, f.list(t, query.ListNPCMindsetsCondition{Limit: 1}))
	require.Equal(t, []string{"C"}, f.list(t, query.ListNPCMindsetsCondition{After: &after, Limit: 10}))
}

func TestNPCMindsetReader_FiltersByPublicationsAndAvailabilitiesAndNameContainsLiterally(t *testing.T) {
	f := newNPCMindsetFixture(t)
	f.put(t, "50%off", "50%off", readmodel.PublicationUnpublished)
	f.put(t, "50xoff", "50xoff", readmodel.PublicationPublished)
	f.put(t, "a_b", "a_b", readmodel.PublicationChanged)

	require.Equal(t, []string{"50xoff", "a_b"}, f.list(t, query.ListNPCMindsetsCondition{
		Publications: []readmodel.Publication{readmodel.PublicationPublished, readmodel.PublicationChanged}, Limit: 10,
	}))
	unavailable := f.npcMindset("unavailable", "unavailable")
	unavailable.Availability, unavailable.Metadata.Availability = readmodel.AvailabilityUnavailable, readmodel.AvailabilityUnavailable
	require.NoError(t, f.writer.Upsert(f.ctx, unavailable))
	require.Equal(t, []string{"unavailable"}, f.list(t, query.ListNPCMindsetsCondition{
		Availabilities: []readmodel.Availability{readmodel.AvailabilityUnavailable}, Limit: 10,
	}))
	require.Equal(t, []string{"50%off"}, f.list(t, query.ListNPCMindsetsCondition{NameContains: "50%", Limit: 10}))
}
