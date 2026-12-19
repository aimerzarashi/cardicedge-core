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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

var (
	starterSetRegisteredAt = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	starterSetChangedAt    = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
)

func TestStarterSet_RegisteredMakesDraftRowWithTheNameAndWithoutAssignments(t *testing.T) {
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	starterSetID := startersettest.ID(t, 1)

	state := readmodel.StarterSet{}.
		Evolve(6, &starterset.RegisteredEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, PublicID: publicID,
			Name: startersettest.Name(t, "Ｓtarter"), RegisteredByOperatorID: by,
		})

	require.Equal(t, publicID, state.StarterSetID)
	require.Equal(t, "starter", state.SortName)
	require.Equal(t, readmodel.AvailabilityAvailable, state.Availability)
	require.Equal(t, readmodel.PublicationUnpublished, state.Publication)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	require.Empty(t, state.PresetDeckIDs)
	require.Empty(t, state.BoardIDs)
	require.Empty(t, state.NPCAvatarIDs)
	require.Equal(t, readmodel.StarterSetMetadata{
		ID: publicID, Name: "Ｓtarter", Availability: readmodel.AvailabilityAvailable, Publication: readmodel.PublicationUnpublished, Revision: 6,
		RegisteredAt: starterSetRegisteredAt, UpdatedAt: starterSetRegisteredAt,
	}, state.Metadata)
}

// 登録の後の操作は、それぞれの値と revision・更新の日時と人を変える。割り当ての順は割り当てた順（残ったもの → 新しいもの）
func TestStarterSet_LaterEventsAdvanceRevision(t *testing.T) {
	starterSetID := startersettest.ID(t, 1)
	by := mustOperatorID(t, 12)
	tests := map[string]struct {
		event             domain.Event
		availability      readmodel.Availability
		publication       readmodel.Publication
		name              string
		unlockPresetDecks []presetdeck.ID
		boards            []board.ID
		npcAvatars        []npcavatar.ID
	}{
		"name_changed": {
			event: &starterset.NameChangedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), PreviousName: startersettest.Name(t, "スターター"), Name: startersettest.Name(t, "Ｆirst"),
				StarterSetID: starterSetID, ChangedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "Ｆirst", unlockPresetDecks: presetDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_preset_decks_unassigned": {
			event: &starterset.UnlockPresetDecksUnassignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, PresetDeckIDs: presetDeckIDs(t, 1), UnassignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_preset_decks_assigned": {
			event: &starterset.UnlockPresetDecksAssignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, PresetDeckIDs: presetDeckIDs(t, 5), AssignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 1, 2, 5), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_boards_unassigned": {
			event: &starterset.UnlockBoardsUnassignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, BoardIDs: boardIDs(t, 3), UnassignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 1, 2), boards: []board.ID{}, npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_boards_assigned": {
			event: &starterset.UnlockBoardsAssignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, BoardIDs: boardIDs(t, 6), AssignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 1, 2), boards: boardIDs(t, 3, 6), npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_npc_avatars_unassigned": {
			event: &starterset.UnlockNPCAvatarsUnassignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, NPCAvatarIDs: npcAvatarIDs(t, 4), UnassignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: []npcavatar.ID{},
		},
		"unlock_npc_avatars_assigned": {
			event: &starterset.UnlockNPCAvatarsAssignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, NPCAvatarIDs: npcAvatarIDs(t, 7), AssignedByOperatorID: by,
			},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationUnpublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4, 7),
		},
		"published": {
			event:        &starterset.PublishedEvent{EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, PublishedByOperatorID: by},
			availability: readmodel.AvailabilityAvailable, publication: readmodel.PublicationPublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"availability_changed": {
			event:        &starterset.AvailabilityChangedEvent{EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, Availability: master.AvailabilityUnavailable, ChangedByOperatorID: by},
			availability: readmodel.AvailabilityUnavailable, publication: readmodel.PublicationUnpublished, name: "スターター", unlockPresetDecks: presetDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := assignedStarterSet(t, starterSetID).Evolve(20, tt.event)

			require.Equal(t, tt.availability, state.Availability)
			require.Equal(t, tt.publication, state.Publication)
			require.Equal(t, tt.availability, state.Metadata.Availability)
			require.Equal(t, tt.publication, state.Metadata.Publication)
			require.Equal(t, tt.name, state.Metadata.Name)
			require.Equal(t, domain.NormalizeName(tt.name), state.SortName)
			require.Equal(t, tt.unlockPresetDecks, state.PresetDeckIDs)
			require.Equal(t, tt.boards, state.BoardIDs)
			require.Equal(t, tt.npcAvatars, state.NPCAvatarIDs)
			require.Equal(t, int64(20), state.Metadata.Revision)
			require.Equal(t, starterSetChangedAt, state.Metadata.UpdatedAt)
			require.Equal(t, by, state.UpdatedBy)
		})
	}
}

// 前の状態の一覧は書き換えない（同じ行から作り直す投影が、前の値を壊さないため）
func TestStarterSet_AssignmentsDoNotChangeTheGivenState(t *testing.T) {
	starterSetID := startersettest.ID(t, 1)
	before := assignedStarterSet(t, starterSetID)

	after := before.Evolve(20, &starterset.UnlockPresetDecksUnassignedEvent{
		EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, PresetDeckIDs: presetDeckIDs(t, 1), UnassignedByOperatorID: mustOperatorID(t, 10),
	})

	require.Equal(t, presetDeckIDs(t, 1, 2), before.PresetDeckIDs)
	require.Equal(t, presetDeckIDs(t, 2), after.PresetDeckIDs)
}

func TestStarterSet_DeletedMarksRowDeleted(t *testing.T) {
	starterSetID := startersettest.ID(t, 1)

	state := assignedStarterSet(t, starterSetID).Evolve(20, &starterset.DeletedEvent{
		EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, Name: startersettest.Name(t, "スターター"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

func TestStarterSet_IgnoresEventsOfOtherResources(t *testing.T) {
	state := readmodel.StarterSet{}.Evolve(5, &board.RegisteredEvent{
		EventMeta: domain.NewEventMeta(starterSetRegisteredAt), Name: boardtest.Name(t, "草原"), BoardID: boardtest.ID(t, 1),
	})

	require.Equal(t, readmodel.StarterSet{}, state)
}

// 名前「スターター」で登録し、プリセットデッキ 1・2、ボード 3、NPC のアバター 4 を割り当てた行（revision は 9）
func assignedStarterSet(t *testing.T, starterSetID starterset.ID) readmodel.StarterSet {
	t.Helper()
	by := mustOperatorID(t, 10)
	return readmodel.StarterSet{}.
		Evolve(6, &starterset.RegisteredEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, PublicID: uuid.New(),
			Name: startersettest.Name(t, "スターター"), RegisteredByOperatorID: by,
		}).
		Evolve(7, &starterset.UnlockPresetDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, PresetDeckIDs: presetDeckIDs(t, 1, 2), AssignedByOperatorID: by,
		}).
		Evolve(8, &starterset.UnlockBoardsAssignedEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, BoardIDs: boardIDs(t, 3), AssignedByOperatorID: by,
		}).
		Evolve(9, &starterset.UnlockNPCAvatarsAssignedEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, NPCAvatarIDs: npcAvatarIDs(t, 4), AssignedByOperatorID: by,
		})
}

func presetDeckIDs(t *testing.T, values ...int64) []presetdeck.ID {
	t.Helper()
	ids := make([]presetdeck.ID, len(values))
	for i, value := range values {
		ids[i] = presetdecktest.ID(t, value)
	}
	return ids
}

func boardIDs(t *testing.T, values ...int64) []board.ID {
	t.Helper()
	ids := make([]board.ID, len(values))
	for i, value := range values {
		ids[i] = boardtest.ID(t, value)
	}
	return ids
}

func npcAvatarIDs(t *testing.T, values ...int64) []npcavatar.ID {
	t.Helper()
	ids := make([]npcavatar.ID, len(values))
	for i, value := range values {
		ids[i] = npcavatartest.ID(t, value)
	}
	return ids
}
