package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 名前の重なりは正規化した名前で比べる（全角・半角や前後の空白だけが違う名前を別にしない）
func TestNameTag_UsesNormalizedName(t *testing.T) {
	full := card.NameTag(cardtest.Name(t, "ＡＢＣ"))
	half := card.NameTag(cardtest.Name(t, " abc "))

	require.Equal(t, half, full)
}

// 画面の revision と比べるタグは、性能の変更ならライフサイクルと性能、使用可否の変更ならライフサイクルと使用可否だけ
// （互いの操作で、画面が見たカードを古くしない）。公開は、公開する中身のすべて
func TestCommand_RevisionTagsSeparateAvailabilityFromSpec(t *testing.T) {
	f := newFixture(t)

	require.ElementsMatch(t, []domain.Tag{card.LifecycleTag(f.id), card.SpecTag(f.id)}, card.ChangeCostCommand{CardID: f.id}.RevisionTags())
	require.ElementsMatch(t, []domain.Tag{card.LifecycleTag(f.id), card.AvailabilityTag(f.id)}, card.ChangeAvailabilityCommand{CardID: f.id}.RevisionTags())
	require.ElementsMatch(t, []domain.Tag{
		card.LifecycleTag(f.id), card.AvailabilityTag(f.id), card.NameOwnerTag(f.id), card.SpecTag(f.id),
	}, card.PublishCommand{CardID: f.id}.RevisionTags())
}

// 公開は、どの画面の revision も古くしない。中身の変更は、公開の画面を古くする
func TestCommand_LastPositionFollowsTheTagsItReads(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	cost := card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}
	publish := card.PublishCommand{CardID: f.id}

	require.Equal(t, int64(1), domain.LastPositionOf(cost.RevisionTags(), load(cost, history...)))
	require.Equal(t, int64(1), domain.LastPositionOf(publish.RevisionTags(), load(publish, history...)))

	history = then(history, decide(t, cost, history...))

	require.Equal(t, int64(3), domain.LastPositionOf(publish.RevisionTags(), load(publish, history...)))
}
