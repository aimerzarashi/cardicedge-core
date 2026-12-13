package readmodel_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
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

func TestNPCAvatar_RegisteredAndNameEventsMakeDraftRowWithoutAssignments(t *testing.T) {
	publicID := uuid.New()
	by := mustOperatorID(t, 10)
	npcAvatarID := npcavatartest.ID(t, 1)

	state := readmodel.NPCAvatar{}.
		Evolve(5, &npcavatar.NPCAvatarRegisteredEvent{
			EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), NPCAvatarID: npcAvatarID, PublicID: publicID, RegisteredByOperatorID: by,
		}).
		Evolve(6, &npcavatar.NPCAvatarNameRegisteredEvent{EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), Name: npcavatartest.Name(t, "Ｇorigan"), NPCAvatarID: npcAvatarID})

	require.Equal(t, publicID, state.NPCAvatarID)
	require.Equal(t, "gorigan", state.SortName)
	require.Equal(t, readmodel.NPCAvatarStatusDraft, state.Status)
	require.Equal(t, by, state.RegisteredBy)
	require.Equal(t, by, state.UpdatedBy)
	require.Empty(t, state.NPCDeckIDs)
	require.Empty(t, state.NPCMindsetIDs)
	require.Equal(t, readmodel.NPCAvatarMetadata{
		ID: publicID, Name: "Ｇorigan", Status: readmodel.NPCAvatarStatusDraft, Revision: 6,
		RegisteredAt: npcAvatarRegisteredAt, UpdatedAt: npcAvatarRegisteredAt,
	}, state.Metadata)
}

// 登録の後の操作は、それぞれの値と revision・更新の日時と人を変える。割り当ての順は割り当てた順（残ったもの → 新しいもの）
func TestNPCAvatar_LaterEventsAdvanceRevision(t *testing.T) {
	npcAvatarID := npcavatartest.ID(t, 1)
	by := mustOperatorID(t, 12)
	tests := map[string]struct {
		event    domain.Event
		status   readmodel.NPCAvatarStatus
		name     string
		decks    []npcdeck.ID
		mindsets []npcmindset.ID
	}{
		"name_changed": {
			event: &npcavatar.NPCAvatarNameChangedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), PreviousName: npcavatartest.Name(t, "ゴリガン"), Name: npcavatartest.Name(t, "Ｆorest"),
				NPCAvatarID: npcAvatarID, ChangedByOperatorID: by,
			},
			status: readmodel.NPCAvatarStatusDraft, name: "Ｆorest", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3),
		},
		"decks_unassigned": {
			event: &npcavatar.NPCAvatarDecksUnassignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 1), UnassignedByOperatorID: by,
			},
			status: readmodel.NPCAvatarStatusDraft, name: "ゴリガン", decks: npcDeckIDs(t, 2), mindsets: npcMindsetIDs(t, 3),
		},
		"decks_assigned": {
			event: &npcavatar.NPCAvatarDecksAssignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 4), AssignedByOperatorID: by,
			},
			status: readmodel.NPCAvatarStatusDraft, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2, 4), mindsets: npcMindsetIDs(t, 3),
		},
		"mindsets_unassigned": {
			event: &npcavatar.NPCAvatarMindsetsUnassignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCMindsetIDs: npcMindsetIDs(t, 3), UnassignedByOperatorID: by,
			},
			status: readmodel.NPCAvatarStatusDraft, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: []npcmindset.ID{},
		},
		"mindsets_assigned": {
			event: &npcavatar.NPCAvatarMindsetsAssignedEvent{
				EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCMindsetIDs: npcMindsetIDs(t, 5), AssignedByOperatorID: by,
			},
			status: readmodel.NPCAvatarStatusDraft, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3, 5),
		},
		"published": {
			event:  &npcavatar.NPCAvatarPublishedEvent{EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, PublishedByOperatorID: by},
			status: readmodel.NPCAvatarStatusPublished, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3),
		},
		"retired": {
			event:  &npcavatar.NPCAvatarRetiredEvent{EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, RetiredByOperatorID: by},
			status: readmodel.NPCAvatarStatusRetired, name: "ゴリガン", decks: npcDeckIDs(t, 1, 2), mindsets: npcMindsetIDs(t, 3),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			state := assignedNPCAvatar(t, npcAvatarID).Evolve(20, tt.event)

			require.Equal(t, tt.status, state.Status)
			require.Equal(t, tt.status, state.Metadata.Status)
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

	after := before.Evolve(20, &npcavatar.NPCAvatarDecksUnassignedEvent{
		EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 1), UnassignedByOperatorID: mustOperatorID(t, 10),
	})

	require.Equal(t, npcDeckIDs(t, 1, 2), before.NPCDeckIDs)
	require.Equal(t, npcDeckIDs(t, 2), after.NPCDeckIDs)
}

func TestNPCAvatar_DeletedMarksRowDeleted(t *testing.T) {
	npcAvatarID := npcavatartest.ID(t, 1)

	state := assignedNPCAvatar(t, npcAvatarID).Evolve(20, &npcavatar.NPCAvatarDeletedEvent{
		EventMeta: domain.NewEventMeta(npcAvatarChangedAt), NPCAvatarID: npcAvatarID, Name: npcavatartest.Name(t, "ゴリガン"), DeletedByOperatorID: mustOperatorID(t, 10),
	})

	require.True(t, state.Deleted)
}

func TestNPCAvatar_IgnoresEventsOfOtherResources(t *testing.T) {
	state := readmodel.NPCAvatar{}.Evolve(5, &board.BoardNameRegisteredEvent{
		EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), Name: boardtest.Name(t, "草原"), BoardID: boardtest.ID(t, 1),
	})

	require.Equal(t, readmodel.NPCAvatar{}, state)
}

// 登録と名前「ゴリガン」を当て、デッキ 1・2 と思考パターン 3 を割り当てた行（revision は 8）
func assignedNPCAvatar(t *testing.T, npcAvatarID npcavatar.ID) readmodel.NPCAvatar {
	t.Helper()
	by := mustOperatorID(t, 10)
	return readmodel.NPCAvatar{}.
		Evolve(5, &npcavatar.NPCAvatarRegisteredEvent{
			EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), NPCAvatarID: npcAvatarID, PublicID: uuid.New(), RegisteredByOperatorID: by,
		}).
		Evolve(6, &npcavatar.NPCAvatarNameRegisteredEvent{EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), Name: npcavatartest.Name(t, "ゴリガン"), NPCAvatarID: npcAvatarID}).
		Evolve(7, &npcavatar.NPCAvatarDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(npcAvatarRegisteredAt), NPCAvatarID: npcAvatarID, NPCDeckIDs: npcDeckIDs(t, 1, 2), AssignedByOperatorID: by,
		}).
		Evolve(8, &npcavatar.NPCAvatarMindsetsAssignedEvent{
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
