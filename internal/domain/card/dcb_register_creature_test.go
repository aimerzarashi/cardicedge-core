package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 登録は、発行した ID の性能・ライフサイクル・名前の持ち主のタグを revision のタグにし、名前のタグは参照のタグにする。
// ほかのカードが手放した名前でも、手放したイベントまで数えた名前のタグの版で書く（同時に同じ名前を取ると衝突する）
func TestRegisterCreatureCommand_ReadsTheCardTagsAndTheNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := other.registerCreature(t, "ドラゴン")
	history = then(history, other.rename(t, "竜", history...))
	name := cardtest.Name(t, "ドラゴン")
	command := card.RegisterCreatureCommand{CardID: f.id, Name: name}

	readTags := append(command.RevisionTags(), command.ReferenceTags()...)
	condition := domain.NewSaveCondition(readTags, load(command, history...), nil)

	require.False(t, evolve(t, command, history...).NameUsed)
	require.ElementsMatch(t, []domain.Tag{card.SpecTag(f.id), card.LifecycleTag(f.id), card.AvailabilityTag(f.id), card.NameOwnerTag(f.id)}, command.RevisionTags())
	require.Equal(t, []domain.Tag{card.NameTag(name)}, command.ReferenceTags())
	for tag, version := range map[domain.Tag]int64{
		card.SpecTag(f.id):         0,
		card.LifecycleTag(f.id):    0,
		card.AvailabilityTag(f.id): 0,
		card.NameTag(name):         2,
		card.NameOwnerTag(f.id):    0,
	} {
		require.Contains(t, condition.Write, tag)
		require.Equal(t, version, condition.Write[tag])
	}
}
