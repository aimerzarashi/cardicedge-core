package presetdeck_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

// 変わった分だけを、カードの ID の順に持つ。外すカードは今の枚数だけ引く
func TestDecideSetCardCounts_EmitsTheChangesInCardOrder(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2, 3))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{3: 1, 2: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 2}, 3, 3, 4), history...)

	require.Equal(t, []domain.Event{&presetdeck.CardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PresetDeckID: f.id,
		Changes:             []presetdeck.CardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}, {CardID: cardtest.ID(t, 3), Delta: -1}},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)}, f.cards(t, then(history, events)...))
}

func TestDecideSetCardCounts_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}, 9), history...)

	require.Empty(t, events)
}

func TestDecideSetCardCounts_RejectsInvalidChanges(t *testing.T) {
	tests := map[string]struct {
		set    map[int64]int
		remove []int64
		want   error
	}{
		"set_and_removed": {set: map[int64]int{1: 1}, remove: []int64{1}, want: presetdeck.ErrCardConflict},
		"over_the_total":  {set: map[int64]int{1: 3, 2: 3}, want: presetdeck.ErrTotalCountTooLarge},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.setCountsCommand(t, tt.set, tt.remove...), then(f.draft(t), publishedCards(t, 1, 2))...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 新しく入れるカードは使用可だけ。使用不可・まだ無いカードを、カードの ID の順にまとめて返す。公開したことが無いカードは入れられる
// （公開のときに確かめる。2026-12-19 オーナー。core#231）
func TestDecideSetCardCounts_RejectsNewCardsNotAvailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredCards(t, 1))
	history = then(history, publishedCards(t, 2))
	history = then(history, unavailableCards(t, 2))

	err := decideError(t, f.setCountsCommand(t, map[int64]int{3: 1, 2: 1, 1: 1}), history...)

	unavailable, ok := errors.AsType[*presetdeck.CardsUnavailableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, presetdeck.ErrCardUnavailable)
	require.Equal(t, []card.ID{cardtest.ID(t, 2), cardtest.ID(t, 3)}, unavailable.CardIDs)
}

// 今入っているカードは、使用不可になっていても残せ、枚数も変えられる（外さずに、ほかのカードだけを変えられるように）
func TestDecideSetCardCounts_KeepsCardsAlreadyInTheDeckAfterTheyBecomeUnavailable(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 1}), history...))
	history = then(history, unavailableCards(t, 1))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 1}), history...)

	require.Equal(t, []presetdeck.CardCountChange{{CardID: cardtest.ID(t, 1), Delta: 1}, {CardID: cardtest.ID(t, 2), Delta: 1}}, events[0].(*presetdeck.CardCountsChangedEvent).Changes)
}

func TestDecideSetCardCounts_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: presetdeck.ErrPresetDeckNotFound},
		"deleted":      {history: fixture.deleted, want: presetdeck.ErrPresetDeckDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.setCountsCommand(t, map[int64]int{1: 1}), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 枚数を決めるカードの使用可否のタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書くのは性能のタグだけ。
// 画面の revision と比べる位置は、プリセットデッキのライフサイクルと性能のイベントだけ（カードの使用可否の変更で、画面が見たプリセットデッキを古くしない）
func TestSetCardCountsCommand_ReadsTheCardAvailabilityWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), unavailableCards(t, 1))
	history = then(history, availableCards(t, 1))
	command := f.setCountsCommand(t, map[int64]int{1: 1})
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, domain.Versions{presetdeck.LifecycleTag(f.id): 1, card.AvailabilityTag(cardtest.ID(t, 1)): 2}, condition.Read)
	require.Equal(t, int64(1), condition.Write[presetdeck.SpecTag(f.id)])
	require.Equal(t, int64(1), domain.LastPositionOf(command.RevisionTags(), loaded))
}
