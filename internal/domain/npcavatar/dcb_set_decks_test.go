package npcavatar_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
)

// 外したものと割り当てたものを、外す → 割り当てるの順に 1 回の保存で出す。一覧の順は割り当てた順（残ったもの → 新しいもの）
func TestDecideSetDecks_UnassignsThenAssignsTheDifference(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2, 3))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1, 2), history...))

	events := f.setDecks(t, f.setDecksCommand(t, 3, 2), history...)

	require.Equal(t, []domain.Event{
		&npcavatar.DecksUnassignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 1), UnassignedByOperatorID: f.operatorID,
		},
		&npcavatar.DecksAssignedEvent{
			EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 3), AssignedByOperatorID: f.operatorID,
		},
	}, events)
	for _, event := range events {
		require.Equal(t, []domain.Tag{npcavatar.DecksSpecTag(f.id)}, event.WriteTags())
	}
	require.Equal(t, deckIDs(t, 2, 3), f.decks(t, then(history, events)...))
}

func TestDecideSetDecks_RejectsDuplicates(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.setDecksCommand(t, 1, 1), f.draft(t)...)

	require.ErrorIs(t, err, npcavatar.ErrAssignmentDuplicated)
}

// 画面の revision を古くしないため
func TestDecideSetDecks_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1, 2), history...))
	tests := map[string]func() []domain.Event{
		"same_empty": func() []domain.Event { return f.setDecks(t, f.setDecksCommand(t), f.draft(t)...) },
		"reordered":  func() []domain.Event { return f.setDecks(t, f.setDecksCommand(t, 2, 1), history...) },
	}
	for name, run := range tests {
		t.Run(name, func(t *testing.T) {
			require.Empty(t, run())
		})
	}
}

// 新しく割り当てるデッキは使用可だけ。無い（登録していない・削除した）ものと使用不可のものを分けて、割り当てる一覧の順にまとめて返す。
// 公開したことが無いデッキは入れられる（公開のときに確かめる。2026-12-19 オーナー。core#231）
func TestDecideSetDecks_RejectsNewDecksNotAvailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredDecks(t, 1))
	history = then(history, publishedDecks(t, 2, 4))
	history = then(history, unavailableDecks(t, 2))
	history = then(history, registeredDecks(t, 5))
	history = then(history, deletedDecks(t, 5))

	err := decideError(t, f.setDecksCommand(t, 4, 3, 2, 1, 5), history...)

	unavailable, ok := errors.AsType[*npcavatar.AssignmentUnavailableError[npcdeck.ID]](err)
	require.True(t, ok)
	require.ErrorIs(t, err, npcavatar.ErrAssignmentUnavailable)
	require.Equal(t, deckIDs(t, 3, 5), unavailable.NotFoundIDs)
	require.Equal(t, deckIDs(t, 2), unavailable.UnavailableIDs)
}

func TestDecideSetDecks_AcceptsNewDecksNeverPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredDecks(t, 1))

	events := f.setDecks(t, f.setDecksCommand(t, 1), history...)

	require.Equal(t, []domain.Event{&npcavatar.DecksAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 1), AssignedByOperatorID: f.operatorID,
	}}, events)
}

// 今の一覧のデッキは、使用不可になっていても残せる（外さずに、ほかのデッキだけを変えられるように）
func TestDecideSetDecks_KeepsDecksAlreadyAssignedAfterTheyBecomeUnavailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2))
	history = then(history, f.setDecks(t, f.setDecksCommand(t, 1), history...))
	history = then(history, unavailableDecks(t, 1))

	events := f.setDecks(t, f.setDecksCommand(t, 1, 2), history...)

	require.Equal(t, []domain.Event{&npcavatar.DecksAssignedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, NPCDeckIDs: deckIDs(t, 2), AssignedByOperatorID: f.operatorID,
	}}, events)
}

func TestDecideSetDecks_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.setDecksCommand(t, 1), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 割り当てるデッキのライフサイクルと使用可否のタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書く版には入れない。
// 画面の revision と比べる位置も、NPC のアバターのライフサイクルと使うデッキのイベントだけ
// （デッキの使用可否の変更で、画面が見た NPC のアバターを古くしない）
func TestSetDecksCommand_ReadsTheDeckLifecycleAndAvailabilityWithoutWritingOrComparingThem(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredDecks(t, 1))
	history = then(history, unavailableDecks(t, 1))
	history = then(history, availableDecks(t, 1))
	command := f.setDecksCommand(t, 1)
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	deckID := npcdecktest.ID(t, 1)
	require.Equal(t, domain.Versions{
		npcavatar.LifecycleTag(f.id):    1,
		npcdeck.LifecycleTag(deckID):    1,
		npcdeck.AvailabilityTag(deckID): 3,
	}, condition.Read)
	require.Equal(t, int64(1), condition.Write[npcavatar.DecksSpecTag(f.id)])
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

// 状態を書き換えないよう、イベント・コマンドが持つ一覧と状態の一覧は別にする
func TestSetDecksCommand_EvolveDoesNotShareTheListWithTheCommandOrTheEvent(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedDecks(t, 1, 2))
	command := f.setDecksCommand(t, 1, 2)
	events := f.setDecks(t, command, history...)
	decks := f.decks(t, then(history, events)...)

	command.NPCDeckIDs[0] = npcdecktest.ID(t, 9)
	assigned, ok := events[0].(*npcavatar.DecksAssignedEvent)
	require.True(t, ok)
	assigned.NPCDeckIDs[1] = npcdecktest.ID(t, 8)

	require.Equal(t, deckIDs(t, 1, 2), decks)
}
