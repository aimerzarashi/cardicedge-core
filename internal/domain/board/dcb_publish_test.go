package board_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// 公開した時点の姿をまるごと持ち、公開のタグだけを書く。中身が同じでも、公開するたびに出す
func TestDecidePublish_EmitsTheSnapshotEveryTime(t *testing.T) {
	f := newFixture(t)
	history := f.publishable(t)

	first := f.publish(t, history...)
	second := f.publish(t, then(history, first)...)

	want := []domain.Event{f.snapshot(t, master.AvailabilityAvailable, richLayout(t), publishedRules(t))}
	require.Equal(t, want, first)
	require.Equal(t, want, second)
	require.Equal(t, []domain.Tag{board.PublicationTag(f.id)}, first[0].WriteTags())
}

// 使用不可なら、空のレイアウトでも公開できる（使用不可になったことを game に伝えるため）
func TestDecidePublish_PublishesUnavailableWithoutCheckingTheLayout(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))

	events := f.publish(t, history...)

	require.Equal(t, []domain.Event{
		f.snapshot(t, master.AvailabilityUnavailable, board.EmptyLayout(boardtest.Size(t, 8, 8)), initialDefaultRules(t)),
	}, events)
}

// 理由は 1 つ目で止めずにすべて返す。順は 拠点の数 → チェックポイント → 相手のいない転送円・橋 → 大きさの範囲
func TestDecidePublish_RejectsWithEveryProblemInOrder(t *testing.T) {
	f := newFixture(t)
	layout := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "base", ""), boardtest.Tile(t, 2, 2, "warp", "")}, nil)
	history := f.withLayout(t, layout)
	f.rules = boardtest.SizeRange(t, 4, 32)

	err := decideError(t, f.publishCommand(), history...)

	notPublishable, ok := errors.AsType[*board.NotPublishableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, board.ErrNotPublishable)
	require.Equal(t, []board.PublishProblem{
		{Kind: board.PublishProblemBaseCount, Positions: []board.Position{boardtest.Position(t, 0, 0), boardtest.Position(t, 1, 0)}},
		{Kind: board.PublishProblemNoCheckpoint},
		{Kind: board.PublishProblemUnpairedTiles, Positions: []board.Position{boardtest.Position(t, 2, 2)}},
		{Kind: board.PublishProblemSizeOutOfRange},
	}, notPublishable.Problems)
}

// 公開した後に範囲を狭めると、中身が正しくても大きさだけが理由になる
func TestDecidePublish_RejectsASizeOutsideTheRange(t *testing.T) {
	f := newFixture(t)
	history := f.publishable(t)
	f.rules = boardtest.SizeRange(t, 5, 32)

	err := decideError(t, f.publishCommand(), history...)

	notPublishable, ok := errors.AsType[*board.NotPublishableError](err)
	require.True(t, ok)
	require.Equal(t, []board.PublishProblem{{Kind: board.PublishProblemSizeOutOfRange}}, notPublishable.Problems)
}

// 公開のタグは書くが、画面の revision と比べない（公開で画面を古くしないため）。中身のタグは読んで比べる
func TestPublishCommand_WritesThePublicationTagWithoutComparingIt(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	command := f.publishCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(1), condition.Write[board.PublicationTag(f.id)])
	require.NotContains(t, condition.Read, board.PublicationTag(f.id))
	require.Equal(t, int64(2), condition.Read[board.LayoutSpecTag(f.id)])
	require.Equal(t, int64(2), condition.Read[board.DefaultRulesSpecTag(f.id)])
	// 最後に中身を変えたイベントの位置。その後の公開は数えない
	require.Equal(t, int64(len(history)-1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
