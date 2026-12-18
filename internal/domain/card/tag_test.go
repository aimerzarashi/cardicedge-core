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

// 画面の revision と比べるタグは、性能の変更ならライフサイクルと性能、公開・使用不可ならライフサイクルだけ
// （性能の変更は公開の位置で古くならず、公開も性能の変更で古くならない）
func TestCommand_RevisionTagsSeparateLifecycleFromSpec(t *testing.T) {
	f := newFixture(t)

	require.ElementsMatch(t, []domain.Tag{card.LifecycleTag(f.id), card.SpecTag(f.id)}, card.ChangeCostCommand{CardID: f.id}.RevisionTags())
	require.Equal(t, []domain.Tag{card.LifecycleTag(f.id)}, card.PublishCommand{CardID: f.id}.RevisionTags())
	require.Equal(t, []domain.Tag{card.LifecycleTag(f.id)}, card.RetireCommand{CardID: f.id}.RevisionTags())
}

// 性能の変更は公開の位置を進めず、公開は性能の変更の位置を進める（性能の変更はライフサイクルも読むため）
func TestCommand_LastPositionFollowsTheTagsItReads(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, decide(t, card.ChangeCostCommand{CardID: f.id, Cost: cardtest.Cost(t, 30)}, history...))
	cost := card.ChangeCostCommand{CardID: f.id}
	publish := card.PublishCommand{CardID: f.id}

	require.Equal(t, int64(3), domain.LastPositionOf(cost.RevisionTags(), load(cost, history...)))
	require.Equal(t, int64(1), domain.LastPositionOf(publish.RevisionTags(), load(publish, history...)))

	history = then(history, f.publish(t, history...))

	require.Equal(t, int64(4), domain.LastPositionOf(cost.RevisionTags(), load(cost, history...)))
	require.Equal(t, int64(4), domain.LastPositionOf(publish.RevisionTags(), load(publish, history...)))
}
