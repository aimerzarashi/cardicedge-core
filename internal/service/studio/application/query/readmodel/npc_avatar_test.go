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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

var (
	npcAvatarRegisteredAt = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	npcAvatarChangedAt    = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
)

func TestNPCAvatar_RegisteredMakesDraftRowWithTheNameAndWithoutAssignments(t *testing.T) {
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	npcAvatarID := npcavatartest.ID(t, 1)

	state := readmodel.NPCAvatar{}.
		Evolve(6, &npcavatar.RegisteredEvent{
			EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), NPCAvatarID: npcAvatarID, PublicID: publicID,
			Name: npcavatartest.Name(t, "Ｇorigan"), RegisteredByOperatorID: by,
		})

	require.Equal(t, publicID, state.NPCAvatarID)
	require.Equal(t, "gorigan", state.SortName)
	require.Equal(t, readmodel.AvailabilityAvailable, state.Availability)
	require.Equal(t, readmodel.PublicationUnpublished, state.Publication)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	require.Empty(t, state.NPCDeckIDs)
	require.Empty(t, state.NPCMindsetIDs)
	require.Equal(t, readmodel.NPCAvatarMetadata{
		ID: publicID, Name: "Ｇorigan", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 6,
		RegisteredAt: npcAvatarRegisteredAt, UpdatedAt: npcAvatarRegisteredAt,
	}, state.Metadata)
}

// 登録の後の操作は、それぞれの値と revision・更新の日時と人を変える。割り当ての順は割り当てた順（残ったもの → 新しいもの）
func TestNPCAvatar_LaterEventsAdvanceRevision(t *testing.T) {
	npcAvatarID := npcavatartest.ID(t, 1)
	by := mustOperatorID(t, 12)
	tests := map[string]struct {
		event        domain.Event
		availability readmodel.Availability
		publication  readmodel.Publication
		name         string
		decks        []npcdeck.ID
		mindsets     []npcmindset.ID
	}{
		"name_changed": {
			event: &npcavatar.NameChangedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), PreviousName: npcavatartest.Name(t, "ゴリガン"), Name: npcavatartest.Name(t, "Ｆorest"),
				NPCAvatarID: npcAvatarID, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "Ｆorest", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3),
		},
		"decks_unassigned": {
			event: &npcavatar.DecksUnassignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 1), UnassignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "ゴリガン", decks: npcDeckIDs(t, 2), mindsets: npcMindsetIDs(t, 3),
		},
		"decks_assigned": {
			event: &npcavatar.DecksAssignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 4), AssignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2, 4), mindsets: npcMindsetIDs(t, 3),
		},
		"mindsets_unassigned": {
			event: &npcavatar.MindsetsUnassignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCMindsetIDs: npcMindsetIDs(t, 3), UnassignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: []npcmindset.ID{},
		},
		"mindsets_assigned": {
			event: &npcavatar.MindsetsAssignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCMindsetIDs: npcMindsetIDs(t, 5), AssignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3, 5),
		},
		"published": {
			event:        &npcavatar.PublishedEvent{EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, PublishedByOperatorID: by},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationPublished, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3),
		},
		"availability_changed": {
			event:        &npcavatar.AvailabilityChangedEvent{EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, Availability: master.AvailabilityUnavailable, ChangedByOperatorID: by},
			availability: readmodel.AvailabilityUnavailable, publication: readmodel.PublicationUnpublished, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := assignedNPCAvatar(t, npcAvatarID).Evolve(20, tt.event)

			require.Equal(t, tt.availability, state.Availability)
			require.Equal(t, tt.publication, state.Publication)
			require.Equal(t, tt.availability, state.Metadata.Availability)
			require.Equal(t, tt.publication, state.Metadata.Publication)
			require.Equal(t, tt.name, state.Metadata.Name)
			require.Equal(t, domain.NormalizeName(tt.name), state.SortName)
			require.Equal(t, tt.decks, state.NPCDeckIDs)
			require.Equal(t, tt.mindsets, state.NPCMindsetIDs)
			require.Equal(t, int64(20), state.Metadata.Revision)
			require.Equal(t, npcAvatarChangedAt, state.Metadata.UpdatedAt)
			require.Equal(t, by, state.UpdatedBy)
		})
	}
}

// 前の状態の一覧は書き換えない（同じ行から作り直す投影が、前の値を壊さないため）
func TestNPCAvatar_AssignmentsDoNotChangeTheGivenState(t *testing.T) {
	npcAvatarID := npcavatartest.ID(t, 1)
	before := assignedNPCAvatar(t, npcAvatarID)

	after := before.Evolve(20, &npcavatar.DecksUnassignedEvent{
		EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 1), UnassignedByOperatorID: mustOperatorID(t, 10),
	})

	require.Equal(t, npcDeckIDs(t, 1, 2), before.NPCDeckIDs)
	require.Equal(t, npcDeckIDs(t, 2), after.NPCDeckIDs)
}

func TestNPCAvatar_DeletedMarksRowDeleted(t *testing.T) {
	npcAvatarID := npcavatartest.ID(t, 1)

	state := assignedNPCAvatar(t, npcAvatarID).Evolve(20, &npcavatar.DeletedEvent{
		EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, Name: npcavatartest.Name(t, "ゴリガン"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

func TestNPCAvatar_IgnoresEventsOfOtherResources(t *testing.T) {
	state := readmodel.NPCAvatar{}.Evolve(5, &board.RegisteredEvent{
		EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), Name: boardtest.Name(t, "草原"), BoardID: boardtest.ID(t, 1),
	})

	require.Equal(t, readmodel.NPCAvatar{}, state)
}

// 名前「ゴリガン」で登録し、デッキ 1・2 と思考パターン 3 を割り当てた行（revision は 8）
func assignedNPCAvatar(t *testing.T, npcAvatarID npcavatar.ID) readmodel.NPCAvatar {
	t.Helper()
	by := mustOperatorID(t, 10)
	return readmodel.NPCAvatar{}.
		Evolve(6, &npcavatar.RegisteredEvent{
			EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), NPCAvatarID: npcAvatarID, PublicID: uuid.New(),
			Name: npcavatartest.Name(t, "ゴリガン"), RegisteredByOperatorID: by,
		}).
		Evolve(7, &npcavatar.DecksAssignedEvent{
			EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 1, 2), AssignedByOperatorID: by,
		}).
		Evolve(8, &npcavatar.MindsetsAssignedEvent{
			EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), NPCAvatarID: npcAvatarID, NPCMindsetIDs: npcMindsetIDs(t, 3), AssignedByOperatorID: by,
		})
}

func npcDeckIDs(t *testing.T, values ...int64) []npcdeck.ID {
	t.Helper()
	ids := make([]npcdeck.ID, len(values))
	for i, value := range values {
		ids[i] = npcdecktest.ID(t, value)
	}
	return ids
}

func npcMindsetIDs(t *testing.T, values ...int64) []npcmindset.ID {
	t.Helper()
	ids := make([]npcmindset.ID, len(values))
	for i, value := range values {
		ids[i] = npcmindsettest.ID(t, value)
	}
	return ids
}
