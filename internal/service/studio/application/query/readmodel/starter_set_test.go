package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

var (
	starterSetRegisteredAt = time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	starterSetChangedAt    = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
)

func TestStarterSet_RegisteredAndNameEventsMakeDraftRowWithoutAssignments(t *testing.T) {
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	starterSetID := startersettest.ID(t, 1)

	state := readmodel.StarterSet{}.
		Evolve(5, &starterset.StarterSetRegisteredEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, PublicID: publicID, RegisteredByOperatorID: by,
		}).
		Evolve(6, &starterset.StarterSetNameRegisteredEvent{EventMeta: domain.NewEventMeta(starterSetRegisteredAt), Name: startersettest.Name(t, "Ｓtarter"), StarterSetID: starterSetID})

	require.Equal(t, publicID, state.StarterSetID)
	require.Equal(t, "starter", state.SortName)
	require.Equal(t, readmodel.StarterSetStatusDraft, state.Status)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	require.Empty(t, state.GrantDeckIDs)
	require.Empty(t, state.BoardIDs)
	require.Empty(t, state.NPCAvatarIDs)
	require.Equal(t, readmodel.StarterSetMetadata{
		ID: publicID, Name: "Ｓtarter", Status: readmodel.StarterSetStatusDraft, Revision: 6,
		RegisteredAt: starterSetRegisteredAt, UpdatedAt: starterSetRegisteredAt,
	}, state.Metadata)
}

// 登録の後の操作は、それぞれの値と revision・更新の日時と人を変える。割り当ての順は割り当てた順（残ったもの → 新しいもの）
func TestStarterSet_LaterEventsAdvanceRevision(t *testing.T) {
	starterSetID := startersettest.ID(t, 1)
	by := mustOperatorID(t, 12)
	tests := map[string]struct {
		event      domain.Event
		status     readmodel.StarterSetStatus
		name       string
		grantDecks []grantdeck.ID
		boards     []board.ID
		npcAvatars []npcavatar.ID
	}{
		"name_changed": {
			event: &starterset.StarterSetNameChangedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), PreviousName: startersettest.Name(t, "スターター"), Name: startersettest.Name(t, "Ｆirst"),
				StarterSetID: starterSetID, ChangedByOperatorID: by,
			},
			status: readmodel.StarterSetStatusDraft, name: "Ｆirst", grantDecks: grantDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"grant_decks_unassigned": {
			event: &starterset.StarterSetGrantDecksUnassignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, GrantDeckIDs: grantDeckIDs(t, 1), UnassignedByOperatorID: by,
			},
			status: readmodel.StarterSetStatusDraft, name: "スターター", grantDecks: grantDeckIDs(t, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"grant_decks_assigned": {
			event: &starterset.StarterSetGrantDecksAssignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, GrantDeckIDs: grantDeckIDs(t, 5), AssignedByOperatorID: by,
			},
			status: readmodel.StarterSetStatusDraft, name: "スターター", grantDecks: grantDeckIDs(t, 1, 2, 5), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_boards_unassigned": {
			event: &starterset.StarterSetUnlockBoardsUnassignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, BoardIDs: boardIDs(t, 3), UnassignedByOperatorID: by,
			},
			status: readmodel.StarterSetStatusDraft, name: "スターター", grantDecks: grantDeckIDs(t, 1, 2), boards: []board.ID{}, npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_boards_assigned": {
			event: &starterset.StarterSetUnlockBoardsAssignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, BoardIDs: boardIDs(t, 6), AssignedByOperatorID: by,
			},
			status: readmodel.StarterSetStatusDraft, name: "スターター", grantDecks: grantDeckIDs(t, 1, 2), boards: boardIDs(t, 3, 6), npcAvatars: npcAvatarIDs(t, 4),
		},
		"unlock_npc_avatars_unassigned": {
			event: &starterset.StarterSetUnlockNPCAvatarsUnassignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, NPCAvatarIDs: npcAvatarIDs(t, 4), UnassignedByOperatorID: by,
			},
			status: readmodel.StarterSetStatusDraft, name: "スターター", grantDecks: grantDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: []npcavatar.ID{},
		},
		"unlock_npc_avatars_assigned": {
			event: &starterset.StarterSetUnlockNPCAvatarsAssignedEvent{
				EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, NPCAvatarIDs: npcAvatarIDs(t, 7), AssignedByOperatorID: by,
			},
			status: readmodel.StarterSetStatusDraft, name: "スターター", grantDecks: grantDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4, 7),
		},
		"published": {
			event:  &starterset.StarterSetPublishedEvent{EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, PublishedByOperatorID: by},
			status: readmodel.StarterSetStatusPublished, name: "スターター", grantDecks: grantDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
		"retired": {
			event:  &starterset.StarterSetRetiredEvent{EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, RetiredByOperatorID: by},
			status: readmodel.StarterSetStatusRetired, name: "スターター", grantDecks: grantDeckIDs(t, 1, 2), boards: boardIDs(t, 3), npcAvatars: npcAvatarIDs(t, 4),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := assignedStarterSet(t, starterSetID).Evolve(20, tt.event)

			require.Equal(t, tt.status, state.Status)
			require.Equal(t, tt.status, state.Metadata.Status)
			require.Equal(t, tt.name, state.Metadata.Name)
			require.Equal(t, domain.NormalizeName(tt.name), state.SortName)
			require.Equal(t, tt.grantDecks, state.GrantDeckIDs)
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

	after := before.Evolve(20, &starterset.StarterSetGrantDecksUnassignedEvent{
		EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, GrantDeckIDs: grantDeckIDs(t, 1), UnassignedByOperatorID: mustOperatorID(t, 10),
	})

	require.Equal(t, grantDeckIDs(t, 1, 2), before.GrantDeckIDs)
	require.Equal(t, grantDeckIDs(t, 2), after.GrantDeckIDs)
}

func TestStarterSet_DeletedMarksRowDeleted(t *testing.T) {
	starterSetID := startersettest.ID(t, 1)

	state := assignedStarterSet(t, starterSetID).Evolve(20, &starterset.StarterSetDeletedEvent{
		EventMeta: domain.NewEventMeta(starterSetChangedAt), StarterSetID: starterSetID, Name: startersettest.Name(t, "スターター"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

func TestStarterSet_IgnoresEventsOfOtherResources(t *testing.T) {
	state := readmodel.StarterSet{}.Evolve(5, &board.BoardNameRegisteredEvent{
		EventMeta: domain.NewEventMeta(starterSetRegisteredAt), Name: boardtest.Name(t, "草原"), BoardID: boardtest.ID(t, 1),
	})

	require.Equal(t, readmodel.StarterSet{}, state)
}

// 登録と名前「スターター」を当て、配布デッキ 1・2、ボード 3、NPC のアバター 4 を割り当てた行（revision は 9）
func assignedStarterSet(t *testing.T, starterSetID starterset.ID) readmodel.StarterSet {
	t.Helper()
	by := mustOperatorID(t, 10)
	return readmodel.StarterSet{}.
		Evolve(5, &starterset.StarterSetRegisteredEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, PublicID: uuid.New(), RegisteredByOperatorID: by,
		}).
		Evolve(6, &starterset.StarterSetNameRegisteredEvent{EventMeta: domain.NewEventMeta(starterSetRegisteredAt), Name: startersettest.Name(t, "スターター"), StarterSetID: starterSetID}).
		Evolve(7, &starterset.StarterSetGrantDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, GrantDeckIDs: grantDeckIDs(t, 1, 2), AssignedByOperatorID: by,
		}).
		Evolve(8, &starterset.StarterSetUnlockBoardsAssignedEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, BoardIDs: boardIDs(t, 3), AssignedByOperatorID: by,
		}).
		Evolve(9, &starterset.StarterSetUnlockNPCAvatarsAssignedEvent{
			EventMeta: domain.NewEventMeta(starterSetRegisteredAt), StarterSetID: starterSetID, NPCAvatarIDs: npcAvatarIDs(t, 4), AssignedByOperatorID: by,
		})
}

func grantDeckIDs(t *testing.T, values ...int64) []grantdeck.ID {
	t.Helper()
	ids := make([]grantdeck.ID, len(values))
	for i, value := range values {
		ids[i] = grantdecktest.ID(t, value)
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
