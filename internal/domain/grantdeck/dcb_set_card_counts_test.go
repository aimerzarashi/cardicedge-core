package grantdeck_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
)

// 変わった分だけを、カードの ID の順に持つ。外すカードは今の枚数だけ引く
func TestDecideGrantDeckSetCardCounts_EmitsTheChangesInCardOrder(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2, 3))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{3: 1, 2: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 2}, 3, 3, 4), history...)

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id,
		Changes:             []grantdeck.GrantDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}, {CardID: cardtest.ID(t, 3), Delta: -1}},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)}, f.cards(t, then(history, events)...))
}

func TestDecideGrantDeckSetCardCounts_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}, 9), history...)

	require.Empty(t, events)
}

func TestDecideGrantDeckSetCardCounts_RejectsInvalidChanges(t *testing.T) {
	tests := map[string]struct {
		set    map[int64]int
		remove []int64
		want   error
	}{
		"set_and_removed": {set: map[int64]int{1: 1}, remove: []int64{1}, want: grantdeck.ErrCardConflict},
		"over_the_total":  {set: map[int64]int{1: 3, 2: 3}, want: grantdeck.ErrTotalCountTooLarge},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			cmd := f.setCountsCommand(t, tt.set, tt.remove...)

			_, err := grantdeck.DecideGrantDeckSetCardCounts(evolve(t, f.setCountsBoundary(cmd), then(f.draft(t), publishedCards(t, 1, 2))...), cmd, changedAt)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 新しく入れるカードは公開中だけ。準備中・使用不可・まだ無いカードを、カードの ID の順にまとめて返す（2026-12-14 オーナー。core#228）
func TestDecideGrantDeckSetCardCounts_RejectsNewCardsNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredCards(t, 1))
	history = then(history, publishedCards(t, 2, 4))
	history = then(history, retiredCards(t, 2))
	cmd := f.setCountsCommand(t, map[int64]int{4: 1, 3: 1, 2: 1, 1: 1})

	_, err := grantdeck.DecideGrantDeckSetCardCounts(evolve(t, f.setCountsBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*grantdeck.CardsUnavailableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, grantdeck.ErrCardUnavailable)
	require.Equal(t, []card.ID{cardtest.ID(t, 1), cardtest.ID(t, 2), cardtest.ID(t, 3)}, unavailable.CardIDs)
}

// 今入っているカードは、使用不可になっていても残せ、枚数も変えられる（外さずに、ほかのカードだけを変えられるように）
func TestDecideGrantDeckSetCardCounts_KeepsCardsAlreadyInTheDeckAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 1}), history...))
	history = then(history, retiredCards(t, 1))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 1}), history...)

	require.Equal(t, []grantdeck.GrantDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 1}, {CardID: cardtest.ID(t, 2), Delta: 1}}, events[0].(*grantdeck.GrantDeckCardCountsChangedEvent).Changes)
}

// 枚数を決めるカードのライフサイクルのタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書く版には入れない。
// 画面の revision と比べる位置も、配布デッキの性能のイベントだけ（カードの公開・使用不可で、画面が見た配布デッキを古くしない）
func TestGrantDeckSetCardCountsBoundary_ReadsTheCardLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	cmd := f.setCountsCommand(t, map[int64]int{1: 1})
	b := f.setCountsBoundary(cmd)

	loaded := load(b, history...)

	require.Equal(t, domain.Versions{card.CardLifecycleTag(cardtest.ID(t, 1)): 2}, b.Condition(loaded).Read)
	require.NotContains(t, b.Condition(loaded).Write, card.CardLifecycleTag(cardtest.ID(t, 1)))
	require.Equal(t, int64(1), b.Condition(loaded).Write[grantdeck.GrantDeckSpecTag(f.id)])
	require.Equal(t, int64(1), b.Position(loaded))
}
