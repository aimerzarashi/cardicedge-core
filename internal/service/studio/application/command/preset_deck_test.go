package command_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestPresetDeckHandler_RegisterMakesAnEmptyDraftUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()

	registered, err := d.presetDecks.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	require.Equal(t, presetdeck.StatusDraft, d.loadPresetDeckStatus(t, ctx, registered.ID))
	require.Empty(t, d.loadPresetDeckCards(t, ctx, registered.ID).Cards)
	nameState, namePosition := d.loadPresetDeckName(t, ctx, registered.ID, name)
	require.Equal(t, name, nameState.Current.String())
	require.Equal(t, namePosition, registered.Revision)
}

func TestPresetDeckHandler_RegisterRejectsNameInUseAndInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()
	_, err := d.presetDecks.Register(ctx, name)
	require.NoError(t, err)

	_, usedErr := d.presetDecks.Register(ctx, name)
	_, blankErr := d.presetDecks.Register(ctx, " ")

	require.ErrorIs(t, usedErr, command.ErrPresetDeckNameAlreadyInUse)
	require.Equal(t, input.Errors{&input.Required{Field: "name"}}, blankErr)
}

func TestPresetDeckHandler_RenameReleasesThePreviousName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	previous, next := uniqueCardName(), uniqueCardName()
	registered, err := d.presetDecks.Register(ctx, previous)
	require.NoError(t, err)

	renamed, err := d.presetDecks.Rename(ctx, registered.ID, registered.Revision, next)
	require.NoError(t, err)
	_, reuseErr := d.presetDecks.Register(ctx, previous)

	require.Greater(t, renamed.Revision, registered.Revision)
	require.NoError(t, reuseErr)
	nameState, _ := d.loadPresetDeckName(t, ctx, registered.ID, next)
	require.Equal(t, next, nameState.Current.String())
}

func TestPresetDeckHandler_RenameRejectsNameInUseAndStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	used := uniqueCardName()
	_, err := d.presetDecks.Register(ctx, used)
	require.NoError(t, err)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.presetDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)

	_, usedErr := d.presetDecks.Rename(ctx, registered.ID, registered.Revision+100, used)
	_, staleErr := d.presetDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())

	require.ErrorIs(t, usedErr, command.ErrPresetDeckNameAlreadyInUse)
	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// 名前の変更は名簿の境界だけを書くので、枚数の変更が見ていた revision を古くしない
func TestPresetDeckHandler_RenameDoesNotMakeTheCountRevisionStale(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 1)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.presetDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)

	_, countErr := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 1}})

	require.NoError(t, countErr)
}

func TestPresetDeckHandler_SetCardCountsSetsAndRemovesCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	first, err := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 3}, {CardID: cards[1], Count: 1}})
	require.NoError(t, err)

	second, err := d.presetDecks.SetCardCounts(ctx, registered.ID, first.Revision, []command.CardCountInput{{CardID: cards[0], Count: 0}, {CardID: cards[1], Count: 2}})

	require.NoError(t, err)
	require.Greater(t, second.Revision, first.Revision)
	require.Equal(t, map[card.ID]card.DeckQuantity{d.cardID(t, ctx, cards[1]): d.quantity(t, 2)}, d.loadPresetDeckCards(t, ctx, registered.ID).Cards)
}

func TestPresetDeckHandler_SetCardCountsRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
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
			_, err := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, tt.cards)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 新しく入れるカードは公開中だけ（準備中・使用不可は入力の誤り）。今入っているカードは、使用不可になっても残せ、枚数も変えられる
// （2026-12-14 オーナー。core#228）
func TestPresetDeckHandler_SetCardCountsAcceptsOnlyPublishedNewCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	kept, retiredCard := cards[0], cards[1]
	draftCard, err := d.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	counted, err := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: kept, Count: 1}})
	require.NoError(t, err)
	for _, publicID := range []uuid.UUID{kept, retiredCard} {
		_, retireErr := d.cards.Retire(ctx, publicID, d.cardPosition(t, ctx, publicID))
		require.NoError(t, retireErr)
	}

	_, rejected := d.presetDecks.SetCardCounts(ctx, registered.ID, counted.Revision, []command.CardCountInput{{CardID: kept, Count: 2}, {CardID: retiredCard, Count: 1}, {CardID: draftCard.ID, Count: 1}})
	_, keptErr := d.presetDecks.SetCardCounts(ctx, registered.ID, counted.Revision, []command.CardCountInput{{CardID: kept, Count: 2}})

	invalid, ok := input.AsErrors(rejected)
	require.True(t, ok)
	require.ElementsMatch(t, []input.Error{&input.Unavailable{Field: "cards.1.cardId"}, &input.Unavailable{Field: "cards.2.cardId"}}, []input.Error(invalid))
	require.NoError(t, keptErr)
	require.Equal(t, 2, d.loadPresetDeckCards(t, ctx, registered.ID).TotalCount())
}

// 読んでから保存するまでの間に新しく入れるカードが使用不可にされたら、カードのライフサイクルのタグ（読むタグ）で保存が衝突する。
// 読み直すと公開中でないので断る。カードの側はプリセットデッキのタグを読まないので、使用不可は待たずに通る
func TestPresetDeckHandler_SetCardCountsConflictsWithTheNewCardRetiredBeforeSaving(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	d := newDeckTest(t, ctx)
	cardPublicID := d.publishedCards(t, ctx, 1)[0]
	cardID := d.cardID(t, ctx, cardPublicID)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	presetDeckID := d.presetDeckID(t, ctx, registered.ID)
	cmd := presetdeck.SetCardCountsCommand{PresetDeckID: presetDeckID, Set: map[card.ID]card.DeckQuantity{cardID: d.quantity(t, 1)}, MatchSpec: d.rules}

	retireFirst := retireBeforeDeciding{SetCardCountsCommand: cmd, retire: func() {
		_, retireErr := d.cards.Retire(ctx, cardPublicID, d.cardPosition(t, ctx, cardPublicID))
		require.NoError(t, retireErr)
	}}

	_, saveErr := domain.ExecuteOnce(ctx, d.store, retireFirst, time.Now())
	_, retried := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cardPublicID, Count: 1}})

	require.ErrorIs(t, saveErr, domain.ErrConflict)
	require.Empty(t, d.loadPresetDeckCards(t, ctx, registered.ID).Cards)
	invalid, ok := input.AsErrors(retried)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Unavailable{Field: "cards.0.cardId"}}, []input.Error(invalid))
}

// 公開中のプリセットデッキも、合計によらず枚数を変えられ、状態は公開中のまま
func TestPresetDeckHandler_SetCardCountsChangesThePublishedDeck(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	published := d.publishedPresetDeck(t, ctx, cards[0], cards[1])

	reduced, err := d.presetDecks.SetCardCounts(ctx, published.ID, published.Revision, []command.CardCountInput{{CardID: cards[1], Count: 1}})

	require.NoError(t, err)
	require.Greater(t, reduced.Revision, published.Revision)
	require.Equal(t, 4, d.loadPresetDeckCards(t, ctx, published.ID).TotalCount())
	require.Equal(t, presetdeck.StatusPublished, d.loadPresetDeckStatus(t, ctx, published.ID))
}

// 公開はカードの構成を見ないので、決まりの合計に届かないデッキも公開できる
func TestPresetDeckHandler_PublishDoesNotCheckTheCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, publishErr := d.presetDecks.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, publishErr)
	require.Equal(t, presetdeck.StatusPublished, d.loadPresetDeckStatus(t, ctx, registered.ID))
}

// 公開・使用不可は性能のタグを読まないので、枚数の変更で画面の revision を古くしない
func TestPresetDeckHandler_CardCountsChangeDoesNotStaleLifecycleOperations(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 1)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, countErr := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 1}})
	_, publishErr := d.presetDecks.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, countErr)
	require.NoError(t, publishErr)
}

// 枚数の変更は自分のライフサイクルのタグも revision と比べるので、公開の後の古い revision では断る
func TestPresetDeckHandler_LifecycleChangeStalesCardCountsChanges(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 1)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, publishErr := d.presetDecks.Publish(ctx, registered.ID, registered.Revision)
	_, countErr := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 1}})

	require.NoError(t, publishErr)
	require.ErrorIs(t, countErr, command.ErrRevisionConflict)
}

func TestPresetDeckHandler_PublishAndRetireMoveTheStatus(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	published := d.publishedPresetDeck(t, ctx, cards[0], cards[1])

	again, err := d.presetDecks.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	retired, err := d.presetDecks.Retire(ctx, published.ID, again.Revision)
	require.NoError(t, err)

	require.Equal(t, published, again)
	require.Greater(t, retired.Revision, published.Revision)
	require.Equal(t, presetdeck.StatusRetired, d.loadPresetDeckStatus(t, ctx, published.ID))
}

func TestPresetDeckHandler_RetireRejectsDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, retireErr := d.presetDecks.Retire(ctx, registered.ID, registered.Revision)

	require.ErrorIs(t, retireErr, command.ErrInvalidPresetDeckStatusTransition)
}

// 削除すると以後の操作は、画面が削除の前に見た revision でも削除済みになり、名前はほかのプリセットデッキが使える
func TestPresetDeckHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()
	registered, err := d.presetDecks.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, d.presetDecks.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := d.presetDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	_, publishErr := d.presetDecks.Publish(ctx, registered.ID, registered.Revision)
	deleteErr := d.presetDecks.Delete(ctx, registered.ID, registered.Revision)
	_, reuseErr := d.presetDecks.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrPresetDeckDeleted)
	require.ErrorIs(t, publishErr, command.ErrPresetDeckDeleted)
	require.ErrorIs(t, deleteErr, command.ErrPresetDeckDeleted)
	require.NoError(t, reuseErr)
}

// 削除はプリセットデッキと名簿の両方の境界で比べる（名前の変更の後に古い revision で消さない）
func TestPresetDeckHandler_DeleteRejectsStaleRevisionAndNotDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.presetDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)
	published := d.publishedPresetDeck(t, ctx, cards[0], cards[1])

	staleErr := d.presetDecks.Delete(ctx, registered.ID, registered.Revision)
	notDraftErr := d.presetDecks.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, notDraftErr, command.ErrPresetDeckNotDraft)
}

func TestPresetDeckHandler_RejectsUnknownPresetDeck(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)

	_, err := d.presetDecks.Retire(ctx, uuid.New(), 0)

	require.ErrorIs(t, err, command.ErrPresetDeckNotFound)
}

// 読んだ後・判断の前にカードを使用不可にする枚数の変更（読んでから保存するまでの間の変更を作る）
type retireBeforeDeciding struct {
	presetdeck.SetCardCountsCommand
	retire func()
}

func (c retireBeforeDeciding) Decide(state presetdeck.SetCardCountsState, now time.Time) ([]domain.Event, error) {
	c.retire()
	return c.SetCardCountsCommand.Decide(state, now)
}
