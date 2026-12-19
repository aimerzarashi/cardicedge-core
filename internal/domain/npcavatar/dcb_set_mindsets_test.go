package npcavatar_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

// 持ち方は使うデッキと同じ
func TestDecideSetMindsets_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedMindsets(t, 1, 2, 3))
	history = then(history, f.setMindsets(t, f.setMindsetsCommand(t, 1, 2), history...))

	events := f.setMindsets(t, f.setMindsetsCommand(t, 3), history...)

	require.Equal(t, []domain.Event{
		&npcavatar.MindsetsUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 1, 2), UnassignedByOperatorID: f.operatorID,
		},
		&npcavatar.MindsetsAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 3), AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{npcavatar.MindsetsSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, mindsetIDs(t, 3), f.mindsets(t, then(history, events)...))
}

func TestDecideSetMindsets_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.setMindsetsCommand(t, 2, 2), f.draft(t)...)

	require.ErrorIs(t, err, npcavatar.ErrAssignmentDuplicated)
}

// 画面の revision を古くしないため
func TestDecideSetMindsets_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)

	events := f.setMindsets(t, f.setMindsetsCommand(t), f.draft(t)...)

	require.Empty(t, events)
}

// 新しく割り当てるものは使用可だけで、公開したことが無くても入れられる（使うデッキと同じ）
func TestDecideSetMindsets_RejectsNewMindsetsNotAvailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredMindsets(t, 1))
	history = then(history, publishedMindsets(t, 2, 4))
	history = then(history, unavailableMindsets(t, 2))
	history = then(history, registeredMindsets(t, 5))
	history = then(history, deletedMindsets(t, 5))

	err := decideError(t, f.setMindsetsCommand(t, 4, 3, 2, 1, 5), history...)

	unavailable, ok := errors.AsType[*npcavatar.AssignmentUnavailableError[npcmindset.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, npcavatar.ErrAssignmentUnavailable)
	require.Equal(t, mindsetIDs(t, 3, 5), unavailable.NotFoundIDs)
	require.Equal(t, mindsetIDs(t, 2), unavailable.UnavailableIDs)
}

func TestDecideSetMindsets_AcceptsNewMindsetsNeverPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredMindsets(t, 1))

	events := f.setMindsets(t, f.setMindsetsCommand(t, 1), history...)

	require.Equal(t, []domain.Event{&npcavatar.MindsetsAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 1), AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideSetMindsets_KeepsMindsetsAlreadyAssignedAfterTheyBecomeUnavailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedMindsets(t, 1, 2))
	history = then(history, f.setMindsets(t, f.setMindsetsCommand(t, 1), history...))
	history = then(history, unavailableMindsets(t, 1))

	events := f.setMindsets(t, f.setMindsetsCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&npcavatar.MindsetsAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCMindsetIDs: mindsetIDs(t, 2), AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideSetMindsets_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcavatar.ErrNPCAvatarNotFound},
		"deleted":      {history: fixture.deleted, want: npcavatar.ErrNPCAvatarDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.setMindsetsCommand(t, 1), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 割り当てる思考パターンのライフサイクルと使用可否のタグは、使うデッキと同じく読むだけ。使うデッキのタグは読まず、互いの revision を古くしない
func TestSetMindsetsCommand_ReadsTheMindsetLifecycleAndAvailabilityWithoutWritingOrComparingThem(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredMindsets(t, 1))
	history = then(history, unavailableMindsets(t, 1))
	history = then(history, availableMindsets(t, 1))
	command := f.setMindsetsCommand(t, 1)
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	mindsetID := npcmindsettest.ID(t, 1)
	require.Equal(t, domain.Versions{
		npcavatar.LifecycleTag(f.id):          1,
		npcmindset.LifecycleTag(mindsetID):    1,
		npcmindset.AvailabilityTag(mindsetID): 3,
	}, condition.Read)
	require.Equal(t, int64(1), condition.Write[npcavatar.MindsetsSpecTag(f.id)])
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
	require.NotContains(t, command.RevisionTags(), npcavatar.DecksSpecTag(f.id))
}
