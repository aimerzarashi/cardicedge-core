package starterset_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// 持ち方は解放するプリセットデッキと同じで、自分の割り当てのタグだけを書く
func TestDecideSetUnlockNPCAvatars_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedNPCAvatars(t, 1, 4))
	history = then(history, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), history...))

	events := f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 4), history...)

	require.Equal(t, []domain.Event{
		&starterset.UnlockNPCAvatarsUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 1),
			UnassignedByOperatorID: f.operatorID,
		},
		&starterset.UnlockNPCAvatarsAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 4),
			AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{starterset.UnlockNPCAvatarsSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, npcAvatarIDs(t, 4), f.unlockNPCAvatars(t, then(history, events)...))
}

func TestDecideSetUnlockNPCAvatars_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.setUnlockNPCAvatarsCommand(t, 3, 3), f.draft(t)...)

	require.ErrorIs(t, err, starterset.ErrAssignmentDuplicated)
}

func TestDecideSetUnlockNPCAvatars_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)

	events := f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t), f.draft(t)...)

	require.Empty(t, events)
}

func TestDecideSetUnlockNPCAvatars_RejectsNewNPCAvatarsNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredNPCAvatars(t, 1))
	history = then(history, publishedNPCAvatars(t, 2, 4))
	history = then(history, retiredNPCAvatars(t, 2))

	err := decideError(t, f.setUnlockNPCAvatarsCommand(t, 4, 3, 2, 1), history...)

	unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[npcavatar.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrAssignmentUnavailable)
	require.Equal(t, npcAvatarIDs(t, 3), unavailable.NotFoundIDs)
	require.Equal(t, npcAvatarIDs(t, 2, 1), unavailable.UnavailableIDs)
}

// 今の一覧のものは、使用不可になっていても残せる
func TestDecideSetUnlockNPCAvatars_KeepsNPCAvatarsAlreadyAssignedAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedNPCAvatars(t, 1, 2))
	history = then(history, f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), history...))
	history = then(history, retiredNPCAvatars(t, 1))

	events := f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&starterset.UnlockNPCAvatarsAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, NPCAvatarIDs: npcAvatarIDs(t, 2),
		AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideSetUnlockNPCAvatars_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: noHistory, want: starterset.ErrStarterSetNotFound},
		"deleted":      {history: fixture.deleted, want: starterset.ErrStarterSetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.setUnlockNPCAvatarsCommand(t, 1), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 割り当てる NPC のアバターのライフサイクルのタグは読むだけ（理由は解放するプリセットデッキと同じ）
func TestSetUnlockNPCAvatarsCommand_ReadsTheNPCAvatarLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedNPCAvatars(t, 1))
	command := f.setUnlockNPCAvatarsCommand(t, 1)
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	npcAvatarTag := npcavatar.LifecycleTag(npcavatartest.ID(t, 1))
	require.Equal(t, domain.Versions{starterset.LifecycleTag(f.id): 1, npcAvatarTag: 2}, condition.Read)
	require.NotContains(t, events[0].WriteTags(), npcAvatarTag)
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
}
