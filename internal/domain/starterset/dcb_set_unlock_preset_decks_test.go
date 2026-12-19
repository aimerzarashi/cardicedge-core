package starterset_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck/presetdecktest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// 外したものと割り当てたものを、外す → 割り当てるの順に 1 回の保存で出す。一覧の順は割り当てた順（残ったもの → 新しいもの）
func TestDecideSetUnlockPresetDecks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedPresetDecks(t, 1, 2, 3))
	history = then(history, f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1, 2), history...))

	events := f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 3, 2), history...)

	require.Equal(t, []domain.Event{
		&starterset.UnlockPresetDecksUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PresetDeckIDs: presetDeckIDs(t, 1),
			UnassignedByOperatorID: f.operatorID,
		},
		&starterset.UnlockPresetDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PresetDeckIDs: presetDeckIDs(t, 3),
			AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{starterset.UnlockPresetDecksSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, presetDeckIDs(t, 2, 3), f.unlockPresetDecks(t, then(history, events)...))
}

func TestDecideSetUnlockPresetDecks_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.setUnlockPresetDecksCommand(t, 1, 1), f.draft(t)...)

	require.ErrorIs(t, err, starterset.ErrAssignmentDuplicated)
}

// 画面で見た revision を古くしないため
func TestDecideSetUnlockPresetDecks_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedPresetDecks(t, 1, 2))
	history = then(history, f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1, 2), history...))
	tests := map[string]struct {
		command starterset.SetUnlockPresetDecksCommand
		history []domain.Event
	}{
		"same_empty": {command: f.setUnlockPresetDecksCommand(t), history: f.draft(t)},
		"reordered":  {command: f.setUnlockPresetDecksCommand(t, 2, 1), history: history},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			events := f.setUnlockPresetDecks(t, tt.command, tt.history...)

			require.Empty(t, events)
		})
	}
}

// 新しく割り当てるものは使用可だけ。無いもの（登録していない・削除した）と使用不可のものを分けて、
// 割り当てる一覧の順にまとめて返す。公開したことが無いものは入れられる（公開のときに確かめる。2026-12-19 オーナー。core#231）
func TestDecideSetUnlockPresetDecks_RejectsNewPresetDecksNotAvailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredPresetDecks(t, 1))
	history = then(history, publishedPresetDecks(t, 2, 4))
	history = then(history, unavailablePresetDecks(t, 2))
	history = then(history, registeredPresetDecks(t, 5))
	history = then(history, deletedPresetDecks(t, 5))

	err := decideError(t, f.setUnlockPresetDecksCommand(t, 4, 3, 2, 1, 5), history...)

	unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[presetdeck.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, starterset.ErrAssignmentUnavailable)
	require.Equal(t, presetDeckIDs(t, 3, 5), unavailable.NotFoundIDs)
	require.Equal(t, presetDeckIDs(t, 2), unavailable.UnavailableIDs)
}

func TestDecideSetUnlockPresetDecks_AcceptsNewPresetDecksNeverPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredPresetDecks(t, 1))

	events := f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1), history...)

	require.Equal(t, []domain.Event{&starterset.UnlockPresetDecksAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PresetDeckIDs: presetDeckIDs(t, 1),
		AssignedByOperatorID: f.operatorID,
	}}, events)
}

// 今の一覧のものは、使用不可になっていても残せる（外さずに、ほかのものだけを変えられるように）
func TestDecideSetUnlockPresetDecks_KeepsPresetDecksAlreadyAssignedAfterTheyBecomeUnavailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedPresetDecks(t, 1, 2))
	history = then(history, f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1), history...))
	history = then(history, unavailablePresetDecks(t, 1))

	events := f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&starterset.UnlockPresetDecksAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PresetDeckIDs: presetDeckIDs(t, 2),
		AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideSetUnlockPresetDecks_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.setUnlockPresetDecksCommand(t, 1), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 割り当てるもののライフサイクルと使用可否のタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書かない。
// 画面の revision と比べる位置も、このスターターセットのライフサイクルと割り当てのイベントだけ
// （相手の使用可否の変更で、画面が見たセットを古くしない）
func TestSetUnlockPresetDecksCommand_ReadsThePresetDeckLifecycleAndAvailabilityWithoutWritingOrComparingThem(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredPresetDecks(t, 1))
	history = then(history, unavailablePresetDecks(t, 1))
	history = then(history, availablePresetDecks(t, 1))
	command := f.setUnlockPresetDecksCommand(t, 1)
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	presetDeckID := presetdecktest.ID(t, 1)
	require.Equal(t, domain.Versions{
		starterset.LifecycleTag(f.id):            1,
		presetdeck.LifecycleTag(presetDeckID):    1,
		presetdeck.AvailabilityTag(presetDeckID): 3,
	}, condition.Read)
	require.NotContains(t, events[0].WriteTags(), presetdeck.LifecycleTag(presetDeckID))
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

// 状態を書き換えないよう、イベント・コマンドが持つ一覧と状態の一覧は別にする
func TestSetUnlockPresetDecksCommand_DoesNotShareTheListWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedPresetDecks(t, 1, 2))
	command := f.setUnlockPresetDecksCommand(t, 1, 2)
	events := f.setUnlockPresetDecks(t, command, history...)
	unlockPresetDecks := f.unlockPresetDecks(t, then(history, events)...)

	command.PresetDeckIDs[0] = presetdecktest.ID(t, 9)
	assigned, ok := events[0].(*starterset.UnlockPresetDecksAssignedEvent)
	require.True(t, ok)
	assigned.PresetDeckIDs[1] = presetdecktest.ID(t, 8)

	require.Equal(t, presetDeckIDs(t, 1, 2), unlockPresetDecks)
}
