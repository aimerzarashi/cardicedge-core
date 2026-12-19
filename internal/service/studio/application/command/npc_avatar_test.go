package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestNPCAvatarHandler_RegisterMakesAnAvailableAvatarWithoutAssignmentsUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	name := uniqueRulesName()

	registered, err := a.handler.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	npcAvatarID := a.resolve(t, ctx, registered.ID)
	require.Empty(t, a.loadDecks(t, ctx, npcAvatarID).NPCDeckIDs)
	require.Empty(t, a.loadMindsets(t, ctx, npcAvatarID).NPCMindsetIDs)
	require.Equal(t, master.PublishReference{Available: true}, a.loadReference(t, ctx, registered.ID))
	nameState := a.loadName(t, ctx, npcAvatarID, name)
	require.Equal(t, name, nameState.Current.String())
	require.Equal(t, nameState.Position, registered.Revision)
}

func TestNPCAvatarHandler_RegisterRejectsNameInUseAndInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	name := uniqueRulesName()
	_, err := a.handler.Register(ctx, name)
	require.NoError(t, err)

	_, usedErr := a.handler.Register(ctx, name)
	_, blankErr := a.handler.Register(ctx, " ")
	_, longErr := a.handler.Register(ctx, "123456789012345678901")

	require.ErrorIs(t, usedErr, command.ErrNPCAvatarNameAlreadyInUse)
	require.Equal(t, input.Errors{&input.Required{Field: "name"}}, blankErr)
	require.Equal(t, input.Errors{&input.TooLong{Field: "name", Max: npcavatar.MaxNameLength}}, longErr)
}

func TestNPCAvatarHandler_RenameReleasesThePreviousName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	previous, next := uniqueRulesName(), uniqueRulesName()
	registered, err := a.handler.Register(ctx, previous)
	require.NoError(t, err)

	renamed, err := a.handler.Rename(ctx, registered.ID, registered.Revision, next)
	require.NoError(t, err)
	_, reuseErr := a.handler.Register(ctx, previous)

	require.Greater(t, renamed.Revision, registered.Revision)
	require.NoError(t, reuseErr)
	require.Equal(t, next, a.loadName(t, ctx, a.resolve(t, ctx, registered.ID), next).Current.String())
}

func TestNPCAvatarHandler_RenameRejectsNameInUseAndStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	used := uniqueRulesName()
	_, err := a.handler.Register(ctx, used)
	require.NoError(t, err)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = a.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	require.NoError(t, err)

	_, usedErr := a.handler.Rename(ctx, registered.ID, registered.Revision+100, used)
	_, staleErr := a.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())

	require.ErrorIs(t, usedErr, command.ErrNPCAvatarNameAlreadyInUse)
	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// 一覧の順は割り当てた順（残ったもの → 新しいもの）で、並べ替えだけでは変わらない
func TestNPCAvatarHandler_SetDecksReplacesTheDecksAndReorderKeepsTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	first, second, third := a.publishedNPCDeck(t, ctx), a.publishedNPCDeck(t, ctx), a.publishedNPCDeck(t, ctx)
	assigned, err := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{first, second})
	require.NoError(t, err)

	changed, err := a.handler.SetDecks(ctx, assigned.ID, assigned.Revision, []uuid.UUID{third, second})
	require.NoError(t, err)
	reordered, reorderErr := a.handler.SetDecks(ctx, changed.ID, changed.Revision, []uuid.UUID{third, second})

	require.NoError(t, reorderErr)
	require.Greater(t, changed.Revision, assigned.Revision)
	require.Equal(t, changed, reordered)
	require.Equal(t, a.npcDeckIDs(t, ctx, second, third), a.loadDecks(t, ctx, a.resolve(t, ctx, registered.ID)).NPCDeckIDs)
}

// 持ち方は使うデッキと同じ
func TestNPCAvatarHandler_SetMindsetsReplacesTheMindsets(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	first, second := a.publishedNPCMindset(t, ctx), a.publishedNPCMindset(t, ctx)
	assigned, err := a.handler.SetMindsets(ctx, registered.ID, registered.Revision, []uuid.UUID{first, second})
	require.NoError(t, err)

	changed, err := a.handler.SetMindsets(ctx, assigned.ID, assigned.Revision, []uuid.UUID{second})

	require.NoError(t, err)
	require.Greater(t, changed.Revision, assigned.Revision)
	require.Equal(t, a.npcMindsetIDs(t, ctx, second), a.loadMindsets(t, ctx, a.resolve(t, ctx, registered.ID)).NPCMindsetIDs)
}

// 削除したものは識別子が残っても「無い」にする。ほかの種類の ID も「無い」
func TestNPCAvatarHandler_SetDecksRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published := a.publishedNPCDeck(t, ctx)
	unavailable, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, unavailableErr := a.npcDecks.ChangeAvailability(ctx, unavailable.ID, unavailable.Revision, "unavailable")
	require.NoError(t, unavailableErr)
	deleted, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	require.NoError(t, a.npcDecks.Delete(ctx, deleted.ID, deleted.Revision))
	mindset := a.publishedNPCMindset(t, ctx)
	tests := map[string]struct {
		deckIDs []uuid.UUID
		want    []input.Error
	}{
		"duplicated":  {deckIDs: []uuid.UUID{published, published}, want: []input.Error{&input.Duplicated{Field: "deckIds.1"}}},
		"unknown":     {deckIDs: []uuid.UUID{published, uuid.New()}, want: []input.Error{&input.NotFound{Field: "deckIds.1"}}},
		"mindset":     {deckIDs: []uuid.UUID{mindset}, want: []input.Error{&input.NotFound{Field: "deckIds.0"}}},
		"deleted":     {deckIDs: []uuid.UUID{published, deleted.ID}, want: []input.Error{&input.NotFound{Field: "deckIds.1"}}},
		"unavailable": {deckIDs: []uuid.UUID{unavailable.ID, published}, want: []input.Error{&input.Unavailable{Field: "deckIds.0"}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := a.handler.SetDecks(ctx, registered.ID, registered.Revision, tt.deckIDs)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

func TestNPCAvatarHandler_SetMindsetsRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published := a.publishedNPCMindset(t, ctx)
	unavailable, err := a.npcMindsets.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, unavailableErr := a.npcMindsets.ChangeAvailability(ctx, unavailable.ID, unavailable.Revision, "unavailable")
	require.NoError(t, unavailableErr)
	tests := map[string]struct {
		mindsetIDs []uuid.UUID
		want       []input.Error
	}{
		"duplicated":  {mindsetIDs: []uuid.UUID{published, published}, want: []input.Error{&input.Duplicated{Field: "mindsetIds.1"}}},
		"unknown":     {mindsetIDs: []uuid.UUID{uuid.New()}, want: []input.Error{&input.NotFound{Field: "mindsetIds.0"}}},
		"unavailable": {mindsetIDs: []uuid.UUID{published, unavailable.ID}, want: []input.Error{&input.Unavailable{Field: "mindsetIds.1"}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := a.handler.SetMindsets(ctx, registered.ID, registered.Revision, tt.mindsetIDs)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 公開していないものも割り当てられる。割り当て済みのものは、その後に使用不可にしても外さずにほかを変えられる
// （使用可かを確かめるのは、新しく割り当てるものだけ）
func TestNPCAvatarHandler_SetDecksAcceptsUnpublishedAndKeepsAnUnavailableDeckAlreadyAssigned(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	kept, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	assigned, err := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{kept.ID})
	require.NoError(t, err)
	_, unavailableErr := a.npcDecks.ChangeAvailability(ctx, kept.ID, kept.Revision, "unavailable")
	require.NoError(t, unavailableErr)
	added := a.publishedNPCDeck(t, ctx)

	_, setErr := a.handler.SetDecks(ctx, assigned.ID, assigned.Revision, []uuid.UUID{kept.ID, added})

	require.NoError(t, setErr)
	require.Equal(t, a.npcDeckIDs(t, ctx, kept.ID, added), a.loadDecks(t, ctx, a.resolve(t, ctx, registered.ID)).NPCDeckIDs)
}

// 使うデッキ・使う思考パターンと名前は別のタグなので、互いの書き込みで画面の revision を古くしない。公開は今の姿をまるごと出すので、
// どれかが変わった後の古い revision では断る
func TestNPCAvatarHandler_AssignmentsAndNameDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	deck, mindset := a.publishedNPCDeck(t, ctx), a.publishedNPCMindset(t, ctx)

	_, decksErr := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{deck})
	_, mindsetsErr := a.handler.SetMindsets(ctx, registered.ID, registered.Revision, []uuid.UUID{mindset})
	_, renameErr := a.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	_, publishErr := a.handler.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, decksErr)
	require.NoError(t, mindsetsErr)
	require.NoError(t, renameErr)
	require.ErrorIs(t, publishErr, command.ErrRevisionConflict)
}

// 新しく割り当てるデッキが、読んでから保存するまでの間に使用不可になれば衝突し、読み直して使えないものとして断る
func TestNPCAvatarHandler_SetDecksConflictsWithTheNewDeckMadeUnavailableBeforeSaving(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	npcAvatarID := a.resolve(t, ctx, registered.ID)
	deck, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	deckIDs := a.npcDeckIDs(t, ctx, deck.ID)
	cmd := npcavatar.SetDecksCommand{NPCAvatarID: npcAvatarID, NPCDeckIDs: deckIDs}

	interrupted := interruptedSetNPCAvatarDecks{SetDecksCommand: cmd, interrupt: func() {
		_, unavailableErr := a.npcDecks.ChangeAvailability(ctx, deck.ID, deck.Revision, "unavailable")
		require.NoError(t, unavailableErr)
	}}

	_, saveErr := domain.ExecuteOnce(ctx, a.store, interrupted, time.Now())
	_, retried := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{deck.ID})

	require.ErrorIs(t, saveErr, domain.ErrConflict)
	require.Empty(t, a.loadDecks(t, ctx, npcAvatarID).NPCDeckIDs)
	invalid, ok := input.AsErrors(retried)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Unavailable{Field: "deckIds.0"}}, []input.Error(invalid))
}

// 割り当ては公開した後も変えられる（core#226 の決定 D）
func TestNPCAvatarHandler_SetDecksChangesThePublishedAvatar(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	published := a.published(t, ctx)
	deck := a.publishedNPCDeck(t, ctx)

	changed, err := a.handler.SetDecks(ctx, published.ID, published.Revision, []uuid.UUID{deck})

	require.NoError(t, err)
	require.Greater(t, changed.Revision, published.Revision)
	require.Equal(t, a.npcDeckIDs(t, ctx, deck), a.loadDecks(t, ctx, a.resolve(t, ctx, published.ID)).NPCDeckIDs)
	require.Equal(t, master.PublishReference{Available: true, Published: true}, a.loadReference(t, ctx, published.ID))
}

// 公開は何度でもでき、そのたびに Snapshot を出す。使用可否と公開は互いに変えない
func TestNPCAvatarHandler_PublishIssuesASnapshotEveryTimeAndKeepsTheAvailability(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	published := a.published(t, ctx)

	again, err := a.handler.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	unavailable, err := a.handler.ChangeAvailability(ctx, published.ID, again.Revision, "unavailable")
	require.NoError(t, err)
	same, err := a.handler.ChangeAvailability(ctx, published.ID, unavailable.Revision, "unavailable")
	require.NoError(t, err)

	require.Greater(t, again.Revision, published.Revision)
	require.Greater(t, unavailable.Revision, again.Revision)
	require.Equal(t, unavailable, same)
	require.Equal(t, master.PublishReference{Published: true}, a.loadReference(t, ctx, published.ID))
}

// 満たしていない条件は、相手の名前と公開 ID を添えて、すべてまとめて返す
func TestNPCAvatarHandler_PublishReturnsEveryUnmetCondition(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	deckName, mindsetName := uniqueRulesName(), uniqueRulesName()
	deck, err := a.npcDecks.Register(ctx, deckName)
	require.NoError(t, err)
	mindset, err := a.npcMindsets.Register(ctx, mindsetName)
	require.NoError(t, err)
	empty, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, decksErr := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{deck.ID})
	require.NoError(t, decksErr)
	assigned, err := a.handler.SetMindsets(ctx, registered.ID, registered.Revision, []uuid.UUID{mindset.ID})
	require.NoError(t, err)
	_, unavailableErr := a.npcDecks.ChangeAvailability(ctx, deck.ID, deck.Revision, "unavailable")
	require.NoError(t, unavailableErr)

	_, emptyErr := a.handler.Publish(ctx, empty.ID, empty.Revision)
	_, publishErr := a.handler.Publish(ctx, registered.ID, assigned.Revision)

	requireNotPublishable(t, emptyErr,
		command.AssignmentMissing{Kind: command.MasterKindNPCDeck},
		command.AssignmentMissing{Kind: command.MasterKindNPCMindset},
	)
	deckReferences := []command.MasterReference{{Kind: command.MasterKindNPCDeck, ID: deck.ID, Name: deckName}}
	mindsetReferences := []command.MasterReference{{Kind: command.MasterKindNPCMindset, ID: mindset.ID, Name: mindsetName}}
	var refused *command.NotPublishableError
	require.ErrorAs(t, publishErr, &refused)
	require.ElementsMatch(t, []command.PublishProblem{
		command.ReferencesUnavailable{References: deckReferences},
		command.ReferencesUnpublished{References: deckReferences},
		command.ReferencesUnpublished{References: mindsetReferences},
	}, refused.Problems)
}

func TestNPCAvatarHandler_ChangeAvailabilityRejectsUnknownValue(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)

	_, err := a.handler.ChangeAvailability(ctx, uuid.New(), 0, "retired")

	require.Equal(t, input.Errors{&input.InvalidFormat{Field: "availability"}}, err)
}

// 削除すると以後の操作は見つからないになり、名前はほかの NPC のアバターが使える
func TestNPCAvatarHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	name := uniqueRulesName()
	registered, err := a.handler.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, a.handler.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := a.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	_, decksErr := a.handler.SetDecks(ctx, registered.ID, registered.Revision, nil)
	_, mindsetsErr := a.handler.SetMindsets(ctx, registered.ID, registered.Revision, nil)
	_, publishErr := a.handler.Publish(ctx, registered.ID, registered.Revision)
	deleteErr := a.handler.Delete(ctx, registered.ID, registered.Revision)
	_, reuseErr := a.handler.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrNPCAvatarDeleted)
	require.ErrorIs(t, decksErr, command.ErrNPCAvatarDeleted)
	require.ErrorIs(t, mindsetsErr, command.ErrNPCAvatarDeleted)
	require.ErrorIs(t, publishErr, command.ErrNPCAvatarDeleted)
	require.ErrorIs(t, deleteErr, command.ErrNPCAvatarDeleted)
	require.NoError(t, reuseErr)
}

// 削除は使うデッキ・使う思考パターン・状態・名簿のすべての境界で比べる（どれかを変えた後に古い revision で消さない）
func TestNPCAvatarHandler_DeleteRejectsStaleRevisionAndPublished(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = a.handler.SetMindsets(ctx, registered.ID, registered.Revision, []uuid.UUID{a.publishedNPCMindset(t, ctx)})
	require.NoError(t, err)
	published := a.published(t, ctx)

	staleErr := a.handler.Delete(ctx, registered.ID, registered.Revision)
	publishedErr := a.handler.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, publishedErr, command.ErrNPCAvatarAlreadyPublished)
}

func TestNPCAvatarHandler_RejectsUnknownNPCAvatar(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)

	_, err := a.handler.ChangeAvailability(ctx, uuid.New(), 0, "unavailable")

	require.ErrorIs(t, err, command.ErrNPCAvatarNotFound)
}

// NPC のアバターのコマンドのテストの道具。割り当てる NPC のデッキ・思考パターンも、それぞれのコマンドで作る
type npcAvatarTest struct {
	decks deckTest
	// 公開できるデッキに入れる、公開したカード
	cards       []uuid.UUID
	store       domain.EventStore
	identifier  domain.Identifier[npcavatar.ID]
	deckIDs     domain.Identifier[npcdeck.ID]
	mindsetIDs  domain.Identifier[npcmindset.ID]
	handler     *command.NPCAvatarHandler
	npcDecks    *command.NPCDeckHandler
	npcMindsets *command.NPCMindsetHandler
}

func newNPCAvatarTest(t *testing.T, ctx context.Context) npcAvatarTest {
	t.Helper()
	registry := loadRegistry(t, ctx)
	store := newMasterStore(t, registry)
	decks := newDeckTest(t, ctx)
	npcAvatarIdentifier := identifier.New(registry, npcavatar.NewID)
	npcDeckIdentifier := identifier.New(registry, npcdeck.NewID)
	npcMindsetIdentifier := identifier.New(registry, npcmindset.NewID)
	return npcAvatarTest{
		decks:       decks,
		cards:       decks.publishedCards(t, ctx, 2),
		store:       store,
		identifier:  npcAvatarIdentifier,
		deckIDs:     npcDeckIdentifier,
		mindsetIDs:  npcMindsetIdentifier,
		handler:     command.NewNPCAvatarHandler(store, npcAvatarIdentifier, npcDeckIdentifier, npcMindsetIdentifier, time.Now),
		npcDecks:    decks.npcDecks,
		npcMindsets: command.NewNPCMindsetHandler(store, npcMindsetIdentifier, time.Now),
	}
}

func (a npcAvatarTest) publishedNPCDeck(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	return a.decks.publishedNPCDeck(t, ctx, a.cards[0], a.cards[1]).ID
}

func (a npcAvatarTest) publishedNPCMindset(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	registered, err := a.npcMindsets.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = a.npcMindsets.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	return registered.ID
}

func (a npcAvatarTest) resolve(t *testing.T, ctx context.Context, publicID uuid.UUID) npcavatar.ID {
	t.Helper()
	npcAvatarID, err := a.identifier.Resolve(ctx, publicID)
	require.NoError(t, err)
	return npcAvatarID
}

func (a npcAvatarTest) npcDeckIDs(t *testing.T, ctx context.Context, publicIDs ...uuid.UUID) []npcdeck.ID {
	t.Helper()
	ids := make([]npcdeck.ID, len(publicIDs))
	for i, publicID := range publicIDs {
		id, err := a.deckIDs.Resolve(ctx, publicID)
		require.NoError(t, err)
		ids[i] = id
	}
	return ids
}

func (a npcAvatarTest) npcMindsetIDs(t *testing.T, ctx context.Context, publicIDs ...uuid.UUID) []npcmindset.ID {
	t.Helper()
	ids := make([]npcmindset.ID, len(publicIDs))
	for i, publicID := range publicIDs {
		id, err := a.mindsetIDs.Resolve(ctx, publicID)
		require.NoError(t, err)
		ids[i] = id
	}
	return ids
}

// 読んだ後・判断の前に割り込まれるデッキの割り当て（読んでから保存するまでの間の変更を作る）
type interruptedSetNPCAvatarDecks struct {
	npcavatar.SetDecksCommand
	interrupt func()
}

func (c interruptedSetNPCAvatarDecks) Decide(state npcavatar.SetDecksState, now time.Time) ([]domain.Event, error) {
	c.interrupt()
	return c.SetDecksCommand.Decide(state, now)
}

// コマンドと同じタグで読む（読むタグ・Evolve・revision のタグの最後の位置をそのまま使う）
func loadNPCAvatarState[S any](t *testing.T, ctx context.Context, store domain.EventStore, command domain.Command[S]) (S, int64) {
	t.Helper()
	loaded, err := store.Load(ctx, append(command.RevisionTags(), command.ReferenceTags()...)...)
	require.NoError(t, err)
	state, err := command.Evolve(loaded)
	require.NoError(t, err)
	return state, domain.LastPositionOf(command.RevisionTags(), loaded)
}

func (a npcAvatarTest) loadDecks(t *testing.T, ctx context.Context, npcAvatarID npcavatar.ID) npcavatar.SetDecksState {
	t.Helper()
	state, _ := loadNPCAvatarState(t, ctx, a.store, npcavatar.SetDecksCommand{NPCAvatarID: npcAvatarID})
	return state
}

func (a npcAvatarTest) loadMindsets(t *testing.T, ctx context.Context, npcAvatarID npcavatar.ID) npcavatar.SetMindsetsState {
	t.Helper()
	state, _ := loadNPCAvatarState(t, ctx, a.store, npcavatar.SetMindsetsCommand{NPCAvatarID: npcAvatarID})
	return state
}

func (a npcAvatarTest) loadReference(t *testing.T, ctx context.Context, publicID uuid.UUID) master.PublishReference {
	t.Helper()
	npcAvatarID := a.resolve(t, ctx, publicID)
	return loadPublishReference(t, ctx, a.store, npcAvatarID, npcavatar.PublishReferenceTags, npcavatar.EvolvePublishReference)
}

// 公開したデッキと思考パターンを 1 つずつ割り当てて公開したアバター
func (a npcAvatarTest) published(t *testing.T, ctx context.Context) command.ChangedNPCAvatar {
	t.Helper()
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, decksErr := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{a.publishedNPCDeck(t, ctx)})
	require.NoError(t, decksErr)
	assigned, err := a.handler.SetMindsets(ctx, registered.ID, registered.Revision, []uuid.UUID{a.publishedNPCMindset(t, ctx)})
	require.NoError(t, err)
	published, err := a.handler.Publish(ctx, registered.ID, assigned.Revision)
	require.NoError(t, err)
	return published
}

type loadedNPCAvatarName struct {
	Current  npcavatar.Name
	Position int64
}

func (a npcAvatarTest) loadName(t *testing.T, ctx context.Context, npcAvatarID npcavatar.ID, nameValue string) loadedNPCAvatarName {
	t.Helper()
	name, err := npcavatar.NewName(nameValue)
	require.NoError(t, err)
	state, position := loadNPCAvatarState(t, ctx, a.store, npcavatar.RenameCommand{NPCAvatarID: npcAvatarID, Name: name})
	return loadedNPCAvatarName{Current: state.Current, Position: position}
}
