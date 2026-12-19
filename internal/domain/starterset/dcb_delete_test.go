package starterset_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset/startersettest"
)

// 削除は、ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く（割り当てのタグは書かない）。
// 名前を手放し、ほかのスターターセットが使える
func TestDecideDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&starterset.DeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, Name: startersettest.Name(t, "スターターセット"),
		DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		starterset.LifecycleTag(f.id),
		starterset.NameTag(startersettest.Name(t, "スターターセット")),
		starterset.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "スターターセット", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかのスターターセットが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む。
// 割り当てのタグは読むだけで、書く版には入れず、進んでいないことだけを確かめる
func TestDecideDelete_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := other.register(t, "セットA")
	history = then(history, f.register(t, "セットB", history...))
	history = then(history, other.rename(t, "セットC", history...))
	history = then(history, f.rename(t, "セットA", history...))
	command := f.deleteCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(3), condition.Write[starterset.NameTag(startersettest.Name(t, "セットA"))])
	require.Equal(t, int64(4), domain.LastPositionOf(command.RevisionTags(), loaded))
	require.Equal(t, int64(1), condition.Read[starterset.UnlockPresetDecksSpecTag(f.id)])
	require.Equal(t, int64(1), condition.Read[starterset.UnlockBoardsSpecTag(f.id)])
	require.Equal(t, int64(1), condition.Read[starterset.UnlockNPCAvatarsSpecTag(f.id)])
}

// 3 つの割り当てのどれかが画面の見た後に変わっていれば、削除は断る（revision のタグに割り当てのタグが入る）
func TestDeleteCommand_ComparesTheRevisionAgainstEachAssignment(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedPresetDecks(t, 1))
	history = then(history, publishedBoards(t, 1))
	history = then(history, publishedNPCAvatars(t, 1))
	command := f.deleteCommand()
	tests := map[string]struct {
		assigned []domain.Event
	}{
		"unlock_preset_decks": {assigned: f.setUnlockPresetDecks(t, f.setUnlockPresetDecksCommand(t, 1), history...)},
		"unlock_boards":       {assigned: f.setUnlockBoards(t, f.setUnlockBoardsCommand(t, 1), history...)},
		"unlock_npc_avatars":  {assigned: f.setUnlockNPCAvatars(t, f.setUnlockNPCAvatarsCommand(t, 1), history...)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			changed := then(history, tt.assigned)

			position := domain.LastPositionOf(command.RevisionTags(), load(command, changed...))

			require.Equal(t, int64(len(changed)), position)
		})
	}
}

// 公開したことがあるものは game に写して配っているため、使用不可にしても消せない
func TestDecideDelete_RejectsAfterPublished(t *testing.T) {
	tests := map[string]func(f fixture, t *testing.T) []domain.Event{
		"published": fixture.published,
		"unavailable": func(f fixture, t *testing.T) []domain.Event {
			history := f.published(t)
			return then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))
		},
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.deleteCommand(), history(f, t)...)

			require.ErrorIs(t, err, starterset.ErrAlreadyPublished)
		})
	}
}

func TestDecideDelete_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.deleteCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
