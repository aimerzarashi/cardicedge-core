package command_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestNPCDeckHandler_RegisterMakesAnEmptyAvailableDeckUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()

	registered, err := d.npcDecks.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	require.Equal(t, master.PublishReference{Available: true}, d.loadNPCDeckReference(t, ctx, registered.ID))
	require.Empty(t, d.loadNPCDeckCards(t, ctx, registered.ID).Cards)
	nameState, namePosition := d.loadNPCDeckName(t, ctx, registered.ID, name)
	require.Equal(t, name, nameState.Current.String())
	require.Equal(t, namePosition, registered.Revision)
}

func TestNPCDeckHandler_RegisterRejectsNameInUseAndInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()
	_, err := d.npcDecks.Register(ctx, name)
	require.NoError(t, err)

	_, usedErr := d.npcDecks.Register(ctx, name)
	_, blankErr := d.npcDecks.Register(ctx, " ")

	require.ErrorIs(t, usedErr, command.ErrNPCDeckNameAlreadyInUse)
	require.Equal(t, input.Errors{&input.Required{Field: "name"}}, blankErr)
}

func TestNPCDeckHandler_RenameReleasesThePreviousName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	previous, next := uniqueCardName(), uniqueCardName()
	registered, err := d.npcDecks.Register(ctx, previous)
	require.NoError(t, err)

	renamed, err := d.npcDecks.Rename(ctx, registered.ID, registered.Revision, next)
	require.NoError(t, err)
	_, reuseErr := d.npcDecks.Register(ctx, previous)

	require.Greater(t, renamed.Revision, registered.Revision)
	require.NoError(t, reuseErr)
	nameState, _ := d.loadNPCDeckName(t, ctx, registered.ID, next)
	require.Equal(t, next, nameState.Current.String())
}

func TestNPCDeckHandler_RenameRejectsNameInUseAndStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	used := uniqueCardName()
	_, err := d.npcDecks.Register(ctx, used)
	require.NoError(t, err)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.npcDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)

	_, usedErr := d.npcDecks.Rename(ctx, registered.ID, registered.Revision+100, used)
	_, staleErr := d.npcDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())

	require.ErrorIs(t, usedErr, command.ErrNPCDeckNameAlreadyInUse)
	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// 名前の変更は名簿の境界だけを書くので、枚数の変更が見ていた revision を古くしない
func TestNPCDeckHandler_RenameDoesNotMakeTheCountRevisionStale(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 1)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.npcDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)

	_, countErr := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 1}})

	require.NoError(t, countErr)
}

func TestNPCDeckHandler_SetCardCountsSetsAndRemovesCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	first, err := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 3}, {CardID: cards[1], Count: 1}})
	require.NoError(t, err)

	second, err := d.npcDecks.SetCardCounts(ctx, registered.ID, first.Revision, []command.CardCountInput{{CardID: cards[0], Count: 0}, {CardID: cards[1], Count: 2}})

	require.NoError(t, err)
	require.Greater(t, second.Revision, first.Revision)
	require.Equal(t, map[card.ID]card.DeckQuantity{d.cardID(t, ctx, cards[1]): d.quantity(t, 2)}, d.loadNPCDeckCards(t, ctx, registered.ID).Cards)
}

func TestNPCDeckHandler_SetCardCountsRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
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
			_, err := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, tt.cards)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 新しく入れるカードは使用可だけ（公開していなくてもよい）。今入っているカードは、使用不可になっても残せ、枚数も変えられる
// （2026-12-19 オーナー。core#231）
func TestNPCDeckHandler_SetCardCountsAcceptsOnlyAvailableNewCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	kept, unavailableCard := cards[0], cards[1]
	unpublishedCard, err := d.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	counted, err := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: kept, Count: 1}})
	require.NoError(t, err)
	d.makeCardUnavailable(t, ctx, kept)
	d.makeCardUnavailable(t, ctx, unavailableCard)

	_, rejected := d.npcDecks.SetCardCounts(ctx, registered.ID, counted.Revision, []command.CardCountInput{{CardID: kept, Count: 2}, {CardID: unavailableCard, Count: 1}})
	_, acceptedErr := d.npcDecks.SetCardCounts(ctx, registered.ID, counted.Revision, []command.CardCountInput{{CardID: kept, Count: 2}, {CardID: unpublishedCard.ID, Count: 1}})

	invalid, ok := input.AsErrors(rejected)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Unavailable{Field: "cards.1.cardId"}}, []input.Error(invalid))
	require.NoError(t, acceptedErr)
	require.Equal(t, 3, d.loadNPCDeckCards(t, ctx, registered.ID).TotalCount())
}

// 読んでから保存するまでの間に新しく入れるカードが使用不可にされたら、カードの使用可否のタグ（読むタグ）で保存が衝突する。
// 読み直すと使用可でないので断る。カードの側は NPC のデッキのタグを読まないので、使用不可は待たずに通る
func TestNPCDeckHandler_SetCardCountsConflictsWithTheNewCardMadeUnavailableBeforeSaving(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	d := newDeckTest(t, ctx)
	cardPublicID := d.publishedCards(t, ctx, 1)[0]
	cardID := d.cardID(t, ctx, cardPublicID)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	npcDeckID := d.npcDeckID(t, ctx, registered.ID)
	cmd := npcdeck.SetCardCountsCommand{NPCDeckID: npcDeckID, Set: map[card.ID]card.DeckQuantity{cardID: d.quantity(t, 1)}, MatchSpec: d.rules}

	interrupted := interruptedSetNPCDeckCardCounts{SetCardCountsCommand: cmd, interrupt: func() {
		d.makeCardUnavailable(t, ctx, cardPublicID)
	}}

	_, saveErr := domain.ExecuteOnce(ctx, d.store, interrupted, time.Now())
	_, retried := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cardPublicID, Count: 1}})

	require.ErrorIs(t, saveErr, domain.ErrConflict)
	require.Empty(t, d.loadNPCDeckCards(t, ctx, registered.ID).Cards)
	invalid, ok := input.AsErrors(retried)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Unavailable{Field: "cards.0.cardId"}}, []input.Error(invalid))
}

// 公開した後も、合計によらず枚数を変えられる（公開の条件は次に公開するときに確かめる）
func TestNPCDeckHandler_SetCardCountsChangesThePublishedDeck(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	published := d.publishedNPCDeck(t, ctx, cards[0], cards[1])

	reduced, err := d.npcDecks.SetCardCounts(ctx, published.ID, published.Revision, []command.CardCountInput{{CardID: cards[1], Count: 1}})

	require.NoError(t, err)
	require.Greater(t, reduced.Revision, published.Revision)
	require.Equal(t, 4, d.loadNPCDeckCards(t, ctx, published.ID).TotalCount())
	require.Equal(t, master.PublishReference{Available: true, Published: true}, d.loadNPCDeckReference(t, ctx, published.ID))
}

// 満たしていない条件は、カードの名前と公開 ID を添えて、すべてまとめて返す
func TestNPCDeckHandler_PublishReturnsEveryUnmetCondition(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	unpublishedCard, err := d.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	unavailableCard := d.publishedCards(t, ctx, 1)[0]
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	counted, err := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: unpublishedCard.ID, Count: 1}, {CardID: unavailableCard, Count: 1}})
	require.NoError(t, err)
	unavailableCardName := uniqueCardName()
	_, renameErr := d.cards.Rename(ctx, unavailableCard, d.cardPosition(t, ctx, unavailableCard), unavailableCardName)
	require.NoError(t, renameErr)
	d.makeCardUnavailable(t, ctx, unavailableCard)

	_, publishErr := d.npcDecks.Publish(ctx, registered.ID, counted.Revision)

	requireNotPublishable(t, publishErr,
		command.DeckTotalCardCountMismatched{TotalCount: 2, RequiredCount: 5},
		command.ReferencesUnavailable{References: []command.MasterReference{
			{Kind: command.MasterKindCard, ID: unavailableCard, Name: unavailableCardName},
		}},
		command.ReferencesUnpublished{References: []command.MasterReference{
			{Kind: command.MasterKindCard, ID: unpublishedCard.ID, Name: unpublishedCard.Name},
		}},
	)
	require.Equal(t, master.PublishReference{Available: true}, d.loadNPCDeckReference(t, ctx, registered.ID))
}

// 使用不可なら中身を確かめずに公開できる（使用不可にしたことを game に伝えるため）
func TestNPCDeckHandler_PublishDoesNotCheckTheCardsWhenUnavailable(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	unavailable, err := d.npcDecks.ChangeAvailability(ctx, registered.ID, registered.Revision, "unavailable")
	require.NoError(t, err)

	_, publishErr := d.npcDecks.Publish(ctx, registered.ID, unavailable.Revision)

	require.NoError(t, publishErr)
	require.Equal(t, master.PublishReference{Published: true}, d.loadNPCDeckReference(t, ctx, registered.ID))
}

// 公開は今の姿をまるごと出すので、画面が見た後に枚数が変わっていれば断る。使用可否の変更は枚数を見ないので通る
func TestNPCDeckHandler_CardCountsChangeStalesPublishButNotAvailability(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, countErr := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: cards[0], Count: 3}, {CardID: cards[1], Count: 2}})
	_, publishErr := d.npcDecks.Publish(ctx, registered.ID, registered.Revision)
	_, availabilityErr := d.npcDecks.ChangeAvailability(ctx, registered.ID, registered.Revision, "unavailable")

	require.NoError(t, countErr)
	require.ErrorIs(t, publishErr, command.ErrRevisionConflict)
	require.NoError(t, availabilityErr)
}

// 公開は中身を変えないので、公開の前に見た revision のままでも枚数を変えられる
func TestNPCDeckHandler_PublishDoesNotStaleCardCountsChanges(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	published := d.publishedNPCDeck(t, ctx, cards[0], cards[1])
	counted := d.loadNPCDeckCardsPosition(t, ctx, published.ID)

	_, countErr := d.npcDecks.SetCardCounts(ctx, published.ID, counted, []command.CardCountInput{{CardID: cards[0], Count: 1}})

	require.Less(t, counted, published.Revision)
	require.NoError(t, countErr)
}

// 公開は何度でもでき、そのたびに Snapshot を出す。使用可否と公開は互いに変えない
func TestNPCDeckHandler_PublishIssuesASnapshotEveryTimeAndKeepsTheAvailability(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	published := d.publishedNPCDeck(t, ctx, cards[0], cards[1])

	again, err := d.npcDecks.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	unavailable, err := d.npcDecks.ChangeAvailability(ctx, published.ID, again.Revision, "unavailable")
	require.NoError(t, err)
	whileUnavailable := d.loadNPCDeckReference(t, ctx, published.ID)
	same, err := d.npcDecks.ChangeAvailability(ctx, published.ID, unavailable.Revision, "unavailable")
	require.NoError(t, err)
	_, availableErr := d.npcDecks.ChangeAvailability(ctx, published.ID, same.Revision, "available")
	require.NoError(t, availableErr)

	require.Greater(t, again.Revision, published.Revision)
	require.Greater(t, unavailable.Revision, again.Revision)
	require.Equal(t, unavailable, same)
	require.Equal(t, master.PublishReference{Published: true}, whileUnavailable)
	require.Equal(t, master.PublishReference{Available: true, Published: true}, d.loadNPCDeckReference(t, ctx, published.ID))
}

func TestNPCDeckHandler_ChangeAvailabilityRejectsUnknownValue(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)

	_, err := d.npcDecks.ChangeAvailability(ctx, uuid.New(), 0, "retired")

	require.Equal(t, input.Errors{&input.InvalidFormat{Field: "availability"}}, err)
}

// 削除すると以後の操作は、画面が削除の前に見た revision でも削除済みになり、名前はほかの NPC のデッキが使える
func TestNPCDeckHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	name := uniqueCardName()
	registered, err := d.npcDecks.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, d.npcDecks.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := d.npcDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	_, publishErr := d.npcDecks.Publish(ctx, registered.ID, registered.Revision)
	deleteErr := d.npcDecks.Delete(ctx, registered.ID, registered.Revision)
	_, reuseErr := d.npcDecks.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrNPCDeckDeleted)
	require.ErrorIs(t, publishErr, command.ErrNPCDeckDeleted)
	require.ErrorIs(t, deleteErr, command.ErrNPCDeckDeleted)
	require.NoError(t, reuseErr)
}

// 削除は NPC のデッキと名簿の両方の境界で比べる（名前の変更の後に古い revision で消さない）
func TestNPCDeckHandler_DeleteRejectsStaleRevisionAndPublished(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)
	cards := d.publishedCards(t, ctx, 2)
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = d.npcDecks.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, err)
	published := d.publishedNPCDeck(t, ctx, cards[0], cards[1])

	staleErr := d.npcDecks.Delete(ctx, registered.ID, registered.Revision)
	publishedErr := d.npcDecks.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, publishedErr, command.ErrNPCDeckAlreadyPublished)
}

func TestNPCDeckHandler_RejectsUnknownNPCDeck(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	d := newDeckTest(t, ctx)

	_, err := d.npcDecks.ChangeAvailability(ctx, uuid.New(), 0, "unavailable")

	require.ErrorIs(t, err, command.ErrNPCDeckNotFound)
}

// 読んだ後・判断の前に割り込まれる枚数の変更（読んでから保存するまでの間の変更を作る）
type interruptedSetNPCDeckCardCounts struct {
	npcdeck.SetCardCountsCommand
	interrupt func()
}

func (c interruptedSetNPCDeckCardCounts) Decide(state npcdeck.SetCardCountsState, now time.Time) ([]domain.Event, error) {
	c.interrupt()
	return c.SetCardCountsCommand.Decide(state, now)
}
