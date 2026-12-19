package npcdeck_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
)

// 削除は、ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く（性能のタグは書かない）。名前を手放し、ほかのNPC のデッキが使える
func TestDecideDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&npcdeck.DeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, Name: npcdecktest.Name(t, "火のデッキ"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcdeck.LifecycleTag(f.id), npcdeck.NameTag(npcdecktest.Name(t, "火のデッキ")), npcdeck.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかのNPC のデッキが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む。
// 性能のタグは読むだけで、書く版には入れず、進んでいないことだけを確かめる
func TestDecideDelete_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := other.register(t, "火のデッキ")
	history = then(history, f.register(t, "水のデッキ", history...))
	history = then(history, other.rename(t, "炎のデッキ", history...))
	history = then(history, f.rename(t, "火のデッキ", history...))
	command := f.deleteCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(3), condition.Write[npcdeck.NameTag(npcdecktest.Name(t, "火のデッキ"))])
	require.Equal(t, int64(4), domain.LastPositionOf(command.RevisionTags(), loaded))
	require.Equal(t, int64(1), condition.Read[npcdeck.SpecTag(f.id)])
}

func TestDecideDelete_RejectsAfterPublished(t *testing.T) {
	f := newFixture(t)

	err := decideError(t, f.deleteCommand(), f.published(t)...)

	require.ErrorIs(t, err, npcdeck.ErrAlreadyPublished)
}

func TestDecideDelete_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcdeck.ErrNPCDeckNotFound},
		"deleted":      {history: fixture.deleted, want: npcdeck.ErrNPCDeckDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.deleteCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
