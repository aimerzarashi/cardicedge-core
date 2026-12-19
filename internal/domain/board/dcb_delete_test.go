package board_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// 削除は、ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く（性能のタグは書かない）。名前を手放し、ほかのボードが使える
func TestDecideDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&board.DeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, Name: boardtest.Name(t, "草原"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		board.LifecycleTag(f.id), board.NameTag(boardtest.Name(t, "草原")), board.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 31).register(t, "草原", then(history, events)...)
}

// 削除は、使用可否・レイアウト・既定のルールのタグも読んで、画面が見た後に変わっていれば断る。公開のタグは読むだけで、画面の revision と比べない
func TestDeleteCommand_ReadsTheSpecAndAvailabilityTagsToo(t *testing.T) {
	f := newFixture(t)
	command := f.deleteCommand()

	require.ElementsMatch(t, []domain.Tag{
		board.LifecycleTag(f.id), board.AvailabilityTag(f.id), board.NameOwnerTag(f.id),
		board.LayoutSpecTag(f.id), board.DefaultRulesSpecTag(f.id),
	}, command.RevisionTags())
	require.Equal(t, []domain.Tag{board.PublicationTag(f.id)}, command.ReferenceTags())
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかのボードが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む。
// 性能のタグは読むだけで、書く版には入れず、進んでいないことだけを確かめる
func TestDecideDelete_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 31)
	history := other.register(t, "草原")
	history = then(history, f.register(t, "砂漠", history...))
	history = then(history, other.rename(t, "荒野", history...))
	history = then(history, f.rename(t, "草原", history...))
	command := f.deleteCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, boardtest.Name(t, "草原"), evolve(t, command, history...).Name)
	require.Equal(t, int64(3), condition.Write[board.NameTag(boardtest.Name(t, "草原"))])
	require.Equal(t, int64(4), domain.LastPositionOf(command.RevisionTags(), loaded))
	require.Equal(t, int64(1), condition.Read[board.LayoutSpecTag(f.id)])
	require.Equal(t, int64(1), condition.Read[board.DefaultRulesSpecTag(f.id)])
}

// 公開したことがあるものはスターターセット・部屋から使われうるため、使用不可にしても消せない
func TestDecideDelete_RejectsAfterPublished(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	tests := map[string][]domain.Event{
		"published":                   published,
		"unavailable_after_published": then(published, f.changeAvailability(t, master.AvailabilityUnavailable, published...)),
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			err := decideError(t, f.deleteCommand(), history...)

			require.ErrorIs(t, err, board.ErrAlreadyPublished)
		})
	}
}

func TestDecideDelete_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: unregistered, want: board.ErrBoardNotFound},
		"deleted":      {history: fixture.deleted, want: board.ErrBoardDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.deleteCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
