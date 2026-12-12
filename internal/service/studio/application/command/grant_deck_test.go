package command_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestGrantDeckHandler_RegisterMakesAnEmptyDraftUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()

	registered, err := d.grantDecks.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	deck := d.loadGrantDeck(t, ctx, registered.ID)
	require.Equal(t, grantdeck.StatusDraft, d.loadGrantDeckStatus(t, ctx, registered.ID))
	require.Empty(t, deck.Cards)
	nameState := d.loadGrantDeckName(t, ctx, deck.ID, name)
	require.Equal(t, name, nameState.Current.String())
	require.Equal(t, nameState.Position, registered.Revision)
}

func TestGrantDeckHandler_RegisterRejectsNameInUseAndInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()
	_, err := d.grantDecks.Register(ctx, name)
	require.NoError(t, err)

	_, usedErr := d.grantDecks.Register(ctx, name)
	_, blankErr := d.grantDecks.Register(ctx, " ")

	require.ErrorIs(t, usedErr, command.ErrGrantDeckNameAlreadyInUse)
	require.Equal(t, input.Errors{&input.Required{Field: "name"}}, blankErr)
}

func TestGrantDeckHandler_RenameReleasesThePreviousName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	previous, next := uniqueCardName(), uniqueCardName()
	registered, err := d.grantDecks.Register(ctx, previous)
	require.NoError(t, err)

	renamed, err := d.grantDecks.Rename(ctx, registered.ID, registered.Revision, next)
	require.NoError(t, err)
	_, reuseErr := d.grantDecks.Register(ctx, previous)

	require.Greater(t, renamed.Revision, registered.Revision)
	require.NoError(t, reuseErr)
	require.Equal(t, next, d.loadGrantDeckName(t, ctx, d.loadGrantDeck(t, ctx, registered.ID).ID, next).Current.String())
}

func TestGrantDeckHandler_RenameRejectsNameInUseAndStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	used := uniqueCardName()
	_, err := d.grantDecks.Register(ctx, used)
	require.NoError(t, err)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.grantDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)

	_, usedErr := d.grantDecks.Rename(ctx, registered.ID, registered.Revision+100, used)
	_, staleErr := d.grantDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())

	require.ErrorIs(t, usedErr, command.ErrGrantDeckNameAlreadyInUse)
	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// 名前の変更は名簿の境界だけを書くので、枚数の変更が見ていた revision を古くしない
func TestGrantDeckHandler_RenameDoesNotMakeTheCountRevisionStale(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 1)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.grantDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)

	_, countErr := d.grantDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 1}})

	require.NoError(t, countErr)
}

func TestGrantDeckHandler_SetCardCountsSetsAndRemovesCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	first, err := d.grantDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 3}, {CardID: cards[1], Count: 1}})
	require.NoError(t, err)

	second, err := d.grantDecks.SetCardCounts(ctx, registered.ID, first.Revision, []command.CardCountInput{{CardID: cards[0], Count: 0}, {CardID: cards[1], Count: 2}})

	require.NoError(t, err)
	require.Greater(t, second.Revision, first.Revision)
	deck := d.loadGrantDeck(t, ctx, registered.ID)
	require.Equal(t, map[card.ID]card.DeckQuantity{d.cardID(t, ctx, cards[1]): d.quantity(t, 2)}, deck.Cards)
}

func TestGrantDeckHandler_SetCardCountsRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	tests := map[string]struct {
		cards []command.CardCountInput
		want  []input.Error
	}{
		"duplicated_and_unknown_card": {
			cards: []command.CardCountInput{{CardID: cards[0], Count: 1}, {CardID: cards[0], Count: 1}, {CardID: uuid.New(), Count: 1}},
			want:  []input.Error{&input.Duplicated{Field: "cards.1.cardId"}, &input.NotFound{Field: "cards.2.cardId"}},
		},
		"count_over_the_max": {
			cards: []command.CardCountInput{{CardID: cards[0], Count: 4}},
			want:  []input.Error{&input.OutOfRange{Field: "cards.0.count", Min: 0, Max: 3}},
		},
		"too_many_entries": {
			cards: make([]command.CardCountInput, 6),
			want:  []input.Error{&input.OutOfRange{Field: "cards", Min: 0, Max: 5}},
		},
		"total_over_the_rules": {
			cards: []command.CardCountInput{{CardID: cards[0], Count: 3}, {CardID: cards[1], Count: 3}},
			want:  []input.Error{&input.TotalTooLarge{Field: "cards", Max: 5}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := d.grantDecks.SetCardCounts(ctx, registered.ID, registered.Revision, tt.cards)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 入れるカードの状態は見ない（準備中・使用不可も入れられる。公開できるかは選ぶときに確かめる。2026-12-11 オーナー。core#223）
func TestGrantDeckHandler_SetCardCountsAcceptsCardsInAnyStatus(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	retiredCard := d.publishedCards(t, ctx, 1)[0]
	_, err := d.cards.Retire(ctx, retiredCard, d.cardPosition(t, ctx, retiredCard))
	require.NoError(t, err)
	draftCard, err := d.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, countErr := d.grantDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: retiredCard, Count: 1}, {CardID: draftCard.ID, Count: 1}})

	require.NoError(t, countErr)
	require.Equal(t, 2, d.loadGrantDeck(t, ctx, registered.ID).TotalCount())
}

// 公開中の配布デッキも、合計によらず枚数を変えられ、状態は公開中のまま
func TestGrantDeckHandler_SetCardCountsChangesThePublishedDeck(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	published := d.publishedGrantDeck(t, ctx, cards[0], cards[1])

	reduced, err := d.grantDecks.SetCardCounts(ctx, published.ID, published.Revision, []command.CardCountInput{{CardID: cards[1], Count: 1}})

	require.NoError(t, err)
	require.Greater(t, reduced.Revision, published.Revision)
	require.Equal(t, 4, d.loadGrantDeck(t, ctx, published.ID).TotalCount())
	require.Equal(t, grantdeck.StatusPublished, d.loadGrantDeckStatus(t, ctx, published.ID))
}

// 公開はカードの構成を見ないので、決まりの合計に届かないデッキも公開できる
func TestGrantDeckHandler_PublishDoesNotCheckTheCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, publishErr := d.grantDecks.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, publishErr)
	require.Equal(t, grantdeck.StatusPublished, d.loadGrantDeckStatus(t, ctx, registered.ID))
}

// 公開（ライフサイクルの状態）と枚数の変更は別の境界なので、互いの書き込みで画面の revision を古くしない
func TestGrantDeckHandler_CardCountsAndLifecycleDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 1)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, publishErr := d.grantDecks.Publish(ctx, registered.ID, registered.Revision)
	_, countErr := d.grantDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 1}})

	require.NoError(t, publishErr)
	require.NoError(t, countErr)
}

func TestGrantDeckHandler_PublishAndRetireMoveTheStatus(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	published := d.publishedGrantDeck(t, ctx, cards[0], cards[1])

	again, err := d.grantDecks.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	retired, err := d.grantDecks.Retire(ctx, published.ID, again.Revision)
	require.NoError(t, err)

	require.Equal(t, published, again)
	require.Greater(t, retired.Revision, published.Revision)
	require.Equal(t, grantdeck.StatusRetired, d.loadGrantDeckStatus(t, ctx, published.ID))
}

func TestGrantDeckHandler_RetireRejectsDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, retireErr := d.grantDecks.Retire(ctx, registered.ID, registered.Revision)

	require.ErrorIs(t, retireErr, command.ErrInvalidGrantDeckStatusTransition)
}

// 削除すると以後の操作は見つからないになり、名前はほかの配布デッキが使える
func TestGrantDeckHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()
	registered, err := d.grantDecks.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, d.grantDecks.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := d.grantDecks.Rename(ctx, registered.ID, registered.Revision+100, uniqueCardName())
	_, publishErr := d.grantDecks.Publish(ctx, registered.ID, registered.Revision+100)
	deleteErr := d.grantDecks.Delete(ctx, registered.ID, registered.Revision+100)
	_, reuseErr := d.grantDecks.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrGrantDeckNotFound)
	require.ErrorIs(t, publishErr, command.ErrGrantDeckNotFound)
	require.ErrorIs(t, deleteErr, command.ErrGrantDeckNotFound)
	require.NoError(t, reuseErr)
}

// 削除は配布デッキと名簿の両方の境界で比べる（名前の変更の後に古い revision で消さない）
func TestGrantDeckHandler_DeleteRejectsStaleRevisionAndNotDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.grantDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)
	published := d.publishedGrantDeck(t, ctx, cards[0], cards[1])

	staleErr := d.grantDecks.Delete(ctx, registered.ID, registered.Revision)
	notDraftErr := d.grantDecks.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, notDraftErr, command.ErrGrantDeckNotDraft)
}

func TestGrantDeckHandler_RejectsUnknownGrantDeck(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)

	_, err := d.grantDecks.Retire(ctx, uuid.New(), 0)

	require.ErrorIs(t, err, command.ErrGrantDeckNotFound)
}
