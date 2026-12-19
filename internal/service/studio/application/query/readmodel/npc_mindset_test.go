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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

var (
	npcMindsetRegisteredAt = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	npcMindsetChangedAt    = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
)

func TestNPCMindset_RegisteredMakesDraftRowWithTheNameAndDefaultWeights(t *testing.T) {
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	npcMindsetID := npcmindsettest.ID(t, 1)

	state := readmodel.NPCMindset{}.
		Evolve(6, &npcmindset.RegisteredEvent{
			EventMeta: domain.NewEventMeta(npcMindsetRegisteredAt), NPCMindsetID: npcMindsetID, PublicID: publicID,
			Name:          npcmindsettest.Name(t, "Ｂalance"),
			ActionWeights: npcmindset.DefaultActionWeights(), CriterionWeights: npcmindset.DefaultCriterionWeights(), RegisteredByOperatorID: by,
		})

	require.Equal(t, publicID, state.NPCMindsetID)
	require.Equal(t, "balance", state.SortName)
	require.Equal(t, readmodel.AvailabilityAvailable, state.Availability)
	require.Equal(t, readmodel.PublicationUnpublished, state.Publication)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	require.Equal(t, "Ｂalance", state.Metadata.Name)
	require.Equal(t, int64(6), state.Metadata.Revision)
	require.Len(t, state.Metadata.ActionWeights, len(matchaction.Actions()))
	require.Equal(t, 1, state.Metadata.ActionWeights[matchaction.ActionEndTurn])
	require.Equal(t, map[npcmindset.Criterion]int{
		npcmindset.CriterionOwnTotalMagic: 1, npcmindset.CriterionRivalTotalMagic: 1, npcmindset.CriterionTerritoryCount: 1,
	}, state.Metadata.CriterionWeights)
	require.Equal(t, npcMindsetRegisteredAt, state.Metadata.RegisteredAt)
	require.Equal(t, npcMindsetRegisteredAt, state.Metadata.UpdatedAt)
}

// 登録の後の操作は、それぞれの値と revision・更新の日時と人を変える
func TestNPCMindset_LaterEventsAdvanceRevision(t *testing.T) {
	npcMindsetID := npcmindsettest.ID(t, 1)
	by := mustOperatorID(t, 12)
	actionWeights := npcmindset.DefaultActionWeights()
	actionWeights[matchaction.ActionPayToll] = npcmindsettest.Weight(t, 0)
	criterionWeights := npcmindsettest.CriterionWeights(t, map[npcmindset.Criterion]int{
		npcmindset.CriterionOwnTotalMagic: 2, npcmindset.CriterionRivalTotalMagic: 1, npcmindset.CriterionTerritoryCount: 1,
	})
	tests := map[string]struct {
		event         domain.Event
		availability  readmodel.Availability
		publication   readmodel.Publication
		name          string
		payToll       int
		ownTotalMagic int
	}{
		"name_changed": {
			event: &npcmindset.NameChangedEvent{
				EventMeta: domain.NewEventMeta(npcMindsetChangedAt), PreviousName: npcmindsettest.Name(t, "バランス"), Name: npcmindsettest.Name(t, "Ａggressive"),
				NPCMindsetID: npcMindsetID, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "Ａggressive", payToll: 1, ownTotalMagic: 1,
		},
		"action_weights_changed": {
			event: &npcmindset.ActionWeightsChangedEvent{
				EventMeta: domain.NewEventMeta(npcMindsetChangedAt), NPCMindsetID: npcMindsetID, ActionWeights: actionWeights, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "バランス", payToll: 0, ownTotalMagic: 1,
		},
		"criterion_weights_changed": {
			event: &npcmindset.CriterionWeightsChangedEvent{
				EventMeta: domain.NewEventMeta(npcMindsetChangedAt), NPCMindsetID: npcMindsetID, CriterionWeights: criterionWeights, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "バランス", payToll: 1, ownTotalMagic: 2,
		},
		"published": {
			event:        &npcmindset.PublishedEvent{EventMeta: domain.NewEventMeta(npcMindsetChangedAt), NPCMindsetID: npcMindsetID, PublishedByOperatorID: by},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationPublished, name: "バランス", payToll: 1, ownTotalMagic: 1,
		},
		"availability_changed": {
			event:        &npcmindset.AvailabilityChangedEvent{EventMeta: domain.NewEventMeta(npcMindsetChangedAt), NPCMindsetID: npcMindsetID, Availability: master.AvailabilityUnavailable, ChangedByOperatorID: by},
			availability: readmodel.AvailabilityUnavailable, publication: readmodel.PublicationUnpublished, name: "バランス", payToll: 1, ownTotalMagic: 1,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := registeredNPCMindset(t, npcMindsetID).Evolve(9, tt.event)

			require.Equal(t, tt.availability, state.Availability)
			require.Equal(t, tt.publication, state.Publication)
			require.Equal(t, tt.availability, state.Metadata.Availability)
			require.Equal(t, tt.publication, state.Metadata.Publication)
			require.Equal(t, tt.name, state.Metadata.Name)
			require.Equal(t, domain.NormalizeName(tt.name), state.SortName)
			require.Equal(t, tt.payToll, state.Metadata.ActionWeights[matchaction.ActionPayToll])
			require.Equal(t, tt.ownTotalMagic, state.Metadata.CriterionWeights[npcmindset.CriterionOwnTotalMagic])
			require.Equal(t, int64(9), state.Metadata.Revision)
			require.Equal(t, npcMindsetChangedAt, state.Metadata.UpdatedAt)
			require.Equal(t, by, state.UpdatedBy)
		})
	}
}

// 前の状態の重みは書き換えない（同じ行から作り直す投影が、前の値を壊さないため）
func TestNPCMindset_WeightsChangeDoesNotChangeTheGivenState(t *testing.T) {
	npcMindsetID := npcmindsettest.ID(t, 1)
	before := registeredNPCMindset(t, npcMindsetID)
	criterionWeights := npcmindsettest.CriterionWeights(t, map[npcmindset.Criterion]int{
		npcmindset.CriterionOwnTotalMagic: 5, npcmindset.CriterionRivalTotalMagic: 5, npcmindset.CriterionTerritoryCount: 5,
	})

	after := before.Evolve(9, &npcmindset.CriterionWeightsChangedEvent{
		EventMeta: domain.NewEventMeta(npcMindsetChangedAt), NPCMindsetID: npcMindsetID, CriterionWeights: criterionWeights, ChangedByOperatorID: mustOperatorID(t, 10),
	})

	require.Equal(t, 1, before.Metadata.CriterionWeights[npcmindset.CriterionOwnTotalMagic])
	require.Equal(t, 5, after.Metadata.CriterionWeights[npcmindset.CriterionOwnTotalMagic])
}

func TestNPCMindset_DeletedMarksRowDeleted(t *testing.T) {
	npcMindsetID := npcmindsettest.ID(t, 1)

	state := registeredNPCMindset(t, npcMindsetID).Evolve(9, &npcmindset.DeletedEvent{
		EventMeta: domain.NewEventMeta(npcMindsetChangedAt), NPCMindsetID: npcMindsetID, Name: npcmindsettest.Name(t, "バランス"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

func TestNPCMindset_IgnoresEventsOfOtherResources(t *testing.T) {
	state := readmodel.NPCMindset{}.Evolve(5, &board.RegisteredEvent{
		EventMeta: domain.NewEventMeta(npcMindsetRegisteredAt), Name: boardtest.Name(t, "草原"), BoardID: boardtest.ID(t, 1),
	})

	require.Equal(t, readmodel.NPCMindset{}, state)
}

// 名前「バランス」で登録した行（revision は 6）
func registeredNPCMindset(t *testing.T, npcMindsetID npcmindset.ID) readmodel.NPCMindset {
	t.Helper()
	return readmodel.NPCMindset{}.
		Evolve(6, &npcmindset.RegisteredEvent{
			EventMeta: domain.NewEventMeta(npcMindsetRegisteredAt), NPCMindsetID: npcMindsetID, PublicID: uuid.New(),
			Name:          npcmindsettest.Name(t, "バランス"),
			ActionWeights: npcmindset.DefaultActionWeights(), CriterionWeights: npcmindset.DefaultCriterionWeights(), RegisteredByOperatorID: mustOperatorID(t, 10),
		})
}
