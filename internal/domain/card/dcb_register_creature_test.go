package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 登録の境界は、発行した ID の性能・ライフサイクル・名前の持ち主のタグと名前のタグに書く。
// ほかのカードが手放した名前でも、手放したイベントまで数えた名前のタグの版で書く（同時に同じ名前を取ると衝突する）
func TestRegisterBoundary_WritesTheCardTagsAndTheNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := other.registerCreature(t, "ドラゴン")
	history = then(history, other.rename(t, "竜", history...))
	name := cardtest.Name(t, "ドラゴン")
	b := card.RegisterCreatureBoundary(f.id, name)

	condition := b.Condition(load(b, history...))

	require.False(t, evolve(t, b, history...).NameUsed)
	for tag, version := range map[domain.Tag]int64{
		card.SpecTag(f.id):      0,
		card.LifecycleTag(f.id): 0,
		card.NameTag(name):      2,
		card.NameOwnerTag(f.id): 0,
	} {
		require.Contains(t, condition.Write, tag)
		require.Equal(t, version, condition.Write[tag])
	}
	require.Empty(t, condition.Read)
}
