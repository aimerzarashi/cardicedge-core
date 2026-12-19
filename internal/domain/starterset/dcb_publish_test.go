package starterset_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// 公開に満たす中身の条件は持たない（解放するプリセットデッキが無くても公開できる。core#227 の決定 H）。公開は公開の枠のタグも書く
func TestDecidePublish_PublishesTheDraftWithoutAssignments(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{
		&starterset.PublishedEvent{
			EventMeta: domain.NewEventMeta(changedAt), StarterSetID: f.id, PublishedByOperatorID: f.operatorID,
		},
	}, events)
	require.Equal(t, []domain.Tag{starterset.LifecycleTag(f.id), starterset.PublicationTag()}, events[0].WriteTags())
}

// 使用不可から公開し直せる
func TestDecidePublish_PublishesTheRetiredAgain(t *testing.T) {
	f := newFixture(t)
	retired := f.retired(t)

	republished := then(retired, f.publish(t, retired...))

	require.Equal(t, starterset.StatusPublished, f.status(t, republished...))
}

// 公開中は同時に MaxPublished まで（決定 J）。ほかのセットを使用不可にすれば枠が空く
func TestDecidePublish_RejectsWhileAnotherIsPublished(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := then(other.published(t), f.draft(t))
	otherRetired := then(history, other.retire(t, history...))

	limitErr := decideError(t, f.publishCommand(), history...)
	events := f.publish(t, otherRetired...)

	require.ErrorIs(t, limitErr, starterset.ErrLimitReached)
	require.Len(t, events, 1)
}

func TestDecidePublish_EmitsNothingWhenAlreadyPublished(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.published(t)...)

	require.Empty(t, events)
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 画面の revision と比べる位置は、このスターターセットのライフサイクルのイベントだけ。
// ほかのスターターセットの公開・使用不可（同じ公開の枠のタグを持つ）では古くならない。保存の条件には公開の枠の版が入る。
// 公開の枠のタグは公開のイベントが書くので、読むタグでも保存の条件の Write に入って同時の公開・使用不可と衝突する
func TestPublishCommand_ComparesOnlyItsOwnLifecycleButWritesThePublicationTag(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := then(f.draft(t), other.draft(t))
	history = then(history, other.publish(t, history...))
	history = then(history, other.retire(t, history...))
	command := f.publishCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
	require.Equal(t, int64(2), condition.Write[starterset.PublicationTag()])
	require.Equal(t, int64(1), condition.Write[starterset.LifecycleTag(f.id)])
	require.NotContains(t, condition.Read, starterset.PublicationTag())
}
