package grantdeck_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

// 削除は、性能・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。名前を手放し、ほかの配布デッキが使える
func TestDecideDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&grantdeck.DeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, Name: grantdecktest.Name(t, "火のデッキ"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		grantdeck.SpecTag(f.id), grantdeck.LifecycleTag(f.id), grantdeck.NameTag(grantdecktest.Name(t, "火のデッキ")), grantdeck.NameOwnerTag(f.id),
	}, events[0].Tags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかの配布デッキが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む
func TestDeleteBoundary_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := other.register(t, "火のデッキ")
	history = then(history, f.register(t, "水のデッキ", history...))
	history = then(history, other.rename(t, "炎のデッキ", history...))
	history = then(history, f.rename(t, "火のデッキ", history...))
	b := grantdeck.DeleteBoundary(f.id)

	loaded := load(b, history...)

	require.Equal(t, grantdecktest.Name(t, "火のデッキ"), evolve(t, b, history...).Name)
	require.Equal(t, int64(3), b.Condition(loaded).Write[grantdeck.NameTag(grantdecktest.Name(t, "火のデッキ"))])
	require.Equal(t, int64(6), b.Position(loaded))
}

func TestDecideDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)

	_, err := grantdeck.DecideDelete(evolve(t, grantdeck.DeleteBoundary(f.id), f.published(t)...), grantdeck.DeleteCommand{GrantDeckID: f.id}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNotDraft)
}
