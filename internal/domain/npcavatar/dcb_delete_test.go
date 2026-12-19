package npcavatar_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar/npcavatartest"
)

// 削除は、ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く（使うデッキ・使う思考パターンのタグは書かない）。
// 名前を手放し、ほかの NPC のアバターが使える
func TestDecideDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&npcavatar.DeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCAvatarID: f.id, Name: npcavatartest.Name(t, "ゴリガン"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcavatar.LifecycleTag(f.id), npcavatar.NameTag(npcavatartest.Name(t, "ゴリガン")), npcavatar.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 51).register(t, "ゴリガン", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかの NPC のアバターが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む。
// 使うデッキ・使う思考パターンのタグは読むだけで、書く版には入れず、進んでいないことだけを確かめる
func TestDecideDelete_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 51)
	history := other.register(t, "ゴリガン")
	history = then(history, f.register(t, "森の番人", history...))
	history = then(history, other.rename(t, "炎の剣士", history...))
	history = then(history, f.rename(t, "ゴリガン", history...))
	command := f.deleteCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(3), condition.Write[npcavatar.NameTag(npcavatartest.Name(t, "ゴリガン"))])
	require.Equal(t, int64(4), domain.LastPositionOf(command.RevisionTags(), loaded))
	require.Equal(t, int64(1), condition.Read[npcavatar.DecksSpecTag(f.id)])
	require.Equal(t, int64(1), condition.Read[npcavatar.MindsetsSpecTag(f.id)])
}

// 公開したことがあるものはスターターセット等から使われうるため、使用不可にしても消せない
func TestDecideDelete_RejectsAfterPublished(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)
	tests := map[string][]domain.Event{
		"published":   published,
		"unavailable": then(published, f.changeAvailability(t, master.AvailabilityUnavailable, published...)),
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			err := decideError(t, f.deleteCommand(), history...)

			require.ErrorIs(t, err, npcavatar.ErrAlreadyPublished)
		})
	}
}

func TestDecideDelete_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.deleteCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
