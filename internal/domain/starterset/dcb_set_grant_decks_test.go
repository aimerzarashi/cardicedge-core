package starterset_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// 外したものと割り当てたものを、外す → 割り当てるの順に 1 回の保存で出す。一覧の順は割り当てた順（残ったもの → 新しいもの）
func TestDecideSetGrantDecks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2, 3))
	history = then(history, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1, 2), history...))

	events := f.setGrantDecks(t, f.setGrantDecksCommand(t, 3, 2), history...)

	require.Equal(t, []domain.Event{
		&starterset.GrantDecksUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 1),
			UnassignedByOperatorID: f.operatorID,
		},
		&starterset.GrantDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 3),
			AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{starterset.GrantDecksSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, grantDeckIDs(t, 2, 3), f.grantDecks(t, then(history, events)...))
}

func TestDecideSetGrantDecks_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.setGrantDecksCommand(t, 1, 1), f.draft(t)...)

	require.ErrorIs(t, err, starterset.ErrAssignmentDuplicated)
}

// 画面で見た revision を古くしないため
func TestDecideSetGrantDecks_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2))
	history = then(history, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1, 2), history...))
	tests := map[string]struct {
		command starterset.SetGrantDecksCommand
		history []domain.Event
	}{
		"same_empty": {command: f.setGrantDecksCommand(t), history: f.draft(t)},
		"reordered":  {command: f.setGrantDecksCommand(t, 2, 1), history: history},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			events := f.setGrantDecks(t, tt.command, tt.history...)

			require.Empty(t, events)
		})
	}
}

// 新しく割り当てるものは公開中だけ。無いもの（登録していない・削除した）と、準備中・使用不可のものを分けて、
// 割り当てる一覧の順にまとめて返す（2026-12-14 オーナー）
func TestDecideSetGrantDecks_RejectsNewGrantDecksNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredGrantDecks(t, 1))
	history = then(history, publishedGrantDecks(t, 2, 4))
	history = then(history, retiredGrantDecks(t, 2))
	history = then(history, deletedGrantDecks(t, 5))

	err := decideError(t, f.setGrantDecksCommand(t, 4, 3, 2, 1, 5), history...)

	unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[grantdeck.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrAssignmentUnavailable)
	require.Equal(t, grantDeckIDs(t, 3, 5), unavailable.NotFoundIDs)
	require.Equal(t, grantDeckIDs(t, 2, 1), unavailable.UnavailableIDs)
}

// 今の一覧のものは、使用不可になっていても残せる（外さずに、ほかのものだけを変えられるように）
func TestDecideSetGrantDecks_KeepsGrantDecksAlreadyAssignedAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2))
	history = then(history, f.setGrantDecks(t, f.setGrantDecksCommand(t, 1), history...))
	history = then(history, retiredGrantDecks(t, 1))

	events := f.setGrantDecks(t, f.setGrantDecksCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&starterset.GrantDecksAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, GrantDeckIDs: grantDeckIDs(t, 2),
		AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideSetGrantDecks_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.setGrantDecksCommand(t, 1), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 割り当てるもののライフサイクルのタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書かない。
// 画面の revision と比べる位置も、このスターターセットのライフサイクルと割り当てのイベントだけ
// （相手の公開・使用不可で、画面が見たセットを古くしない）
func TestSetGrantDecksCommand_ReadsTheGrantDeckLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1))
	command := f.setGrantDecksCommand(t, 1)
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	grantDeckTag := grantdeck.LifecycleTag(grantdecktest.ID(t, 1))
	require.Equal(t, domain.Versions{starterset.LifecycleTag(f.id): 1, grantDeckTag: 2}, condition.Read)
	require.NotContains(t, events[0].WriteTags(), grantDeckTag)
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

// 状態を書き換えないよう、イベント・コマンドが持つ一覧と状態の一覧は別にする
func TestSetGrantDecksCommand_DoesNotShareTheListWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedGrantDecks(t, 1, 2))
	command := f.setGrantDecksCommand(t, 1, 2)
	events := f.setGrantDecks(t, command, history...)
	grantDecks := f.grantDecks(t, then(history, events)...)

	command.GrantDeckIDs[0] = grantdecktest.ID(t, 9)
	assigned, ok := events[0].(*starterset.GrantDecksAssignedEvent)
	require.True(t, ok)
	assigned.GrantDeckIDs[1] = grantdecktest.ID(t, 8)

	require.Equal(t, grantDeckIDs(t, 1, 2), grantDecks)
}
