package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestNPCAvatarHandler_RegisterMakesADraftWithoutAssignmentsUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	name := uniqueRulesName()

	registered, err := a.handler.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	npcAvatarID := a.resolve(t, ctx, registered.ID)
	require.Empty(t, a.loadDecks(t, ctx, npcAvatarID).NPCDeckIDs)
	require.Empty(t, a.loadMindsets(t, ctx, npcAvatarID).NPCMindsetIDs)
	require.Equal(t, npcavatar.StatusDraft, a.loadStatus(t, ctx, npcAvatarID))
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
	draft, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	deleted, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	require.NoError(t, a.npcDecks.Delete(ctx, deleted.ID, deleted.Revision))
	mindset := a.publishedNPCMindset(t, ctx)
	tests := map[string]struct {
		deckIDs []uuid.UUID
		want    []input.Error
	}{
		"duplicated": {deckIDs: []uuid.UUID{published, published}, want: []input.Error{&input.Duplicated{Field: "deckIds.1"}}},
		"unknown":    {deckIDs: []uuid.UUID{published, uuid.New()}, want: []input.Error{&input.NotFound{Field: "deckIds.1"}}},
		"mindset":    {deckIDs: []uuid.UUID{mindset}, want: []input.Error{&input.NotFound{Field: "deckIds.0"}}},
		"deleted":    {deckIDs: []uuid.UUID{published, deleted.ID}, want: []input.Error{&input.NotFound{Field: "deckIds.1"}}},
		"draft":      {deckIDs: []uuid.UUID{draft.ID, published}, want: []input.Error{&input.Unavailable{Field: "deckIds.0"}}},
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
	draft, err := a.npcMindsets.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	tests := map[string]struct {
		mindsetIDs []uuid.UUID
		want       []input.Error
	}{
		"duplicated": {mindsetIDs: []uuid.UUID{published, published}, want: []input.Error{&input.Duplicated{Field: "mindsetIds.1"}}},
		"unknown":    {mindsetIDs: []uuid.UUID{uuid.New()}, want: []input.Error{&input.NotFound{Field: "mindsetIds.0"}}},
		"draft":      {mindsetIDs: []uuid.UUID{published, draft.ID}, want: []input.Error{&input.Unavailable{Field: "mindsetIds.1"}}},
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

// 割り当て済みのものは、その後に使用不可にしても外さずにほかを変えられる（確かめるのは新しく割り当てるものだけ）
func TestNPCAvatarHandler_SetDecksKeepsARetiredDeckAlreadyAssigned(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	kept, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	keptPublished, err := a.npcDecks.Publish(ctx, kept.ID, kept.Revision)
	require.NoError(t, err)
	assigned, err := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{kept.ID})
	require.NoError(t, err)
	_, err = a.npcDecks.Retire(ctx, kept.ID, keptPublished.Revision)
	require.NoError(t, err)
	added := a.publishedNPCDeck(t, ctx)

	_, setErr := a.handler.SetDecks(ctx, assigned.ID, assigned.Revision, []uuid.UUID{kept.ID, added})

	require.NoError(t, setErr)
	require.Equal(t, a.npcDeckIDs(t, ctx, kept.ID, added), a.loadDecks(t, ctx, a.resolve(t, ctx, registered.ID)).NPCDeckIDs)
}

// 使うデッキ・使う思考パターンと名前は別のタグなので、互いの書き込みで画面の revision を古くしない。公開はどれのタグも読まないので、最後でも通る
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
	require.NoError(t, publishErr)
}

// 新しく割り当てるデッキが、読んでから保存するまでの間に使用不可になれば衝突し、読み直して使えないものとして断る
func TestNPCAvatarHandler_SetDecksConflictsWithTheNewDeckRetiredBeforeSaving(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	npcAvatarID := a.resolve(t, ctx, registered.ID)
	deck, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	deckPublished, err := a.npcDecks.Publish(ctx, deck.ID, deck.Revision)
	require.NoError(t, err)
	deckIDs := a.npcDeckIDs(t, ctx, deck.ID)
	cmd := npcavatar.SetDecksCommand{NPCAvatarID: npcAvatarID, NPCDeckIDs: deckIDs}

	retireFirst := retireBeforeDecidingNPCAvatar{SetDecksCommand: cmd, retire: func() {
		_, retireErr := a.npcDecks.Retire(ctx, deck.ID, deckPublished.Revision)
		require.NoError(t, retireErr)
	}}

	_, saveErr := domain.ExecuteOnce(ctx, a.store, retireFirst, time.Now())
	_, retried := a.handler.SetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{deck.ID})

	require.ErrorIs(t, saveErr, domain.ErrConflict)
	require.Empty(t, a.loadDecks(t, ctx, npcAvatarID).NPCDeckIDs)
	invalid, ok := input.AsErrors(retried)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Unavailable{Field: "deckIds.0"}}, []input.Error(invalid))
}

// 割り当ては状態によらず変えられ、状態は公開中のまま（core#226 の決定 D）
func TestNPCAvatarHandler_SetDecksChangesThePublishedAvatar(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := a.handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	deck := a.publishedNPCDeck(t, ctx)

	changed, err := a.handler.SetDecks(ctx, published.ID, published.Revision, []uuid.UUID{deck})

	require.NoError(t, err)
	require.Greater(t, changed.Revision, published.Revision)
	npcAvatarID := a.resolve(t, ctx, registered.ID)
	require.Equal(t, a.npcDeckIDs(t, ctx, deck), a.loadDecks(t, ctx, npcAvatarID).NPCDeckIDs)
	require.Equal(t, npcavatar.StatusPublished, a.loadStatus(t, ctx, npcAvatarID))
}

// 公開に満たす条件は無く、割り当てが無くても公開できる（core#226 の決定 H）
func TestNPCAvatarHandler_PublishAndRetireMoveTheStatusWithoutAssignments(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := a.handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)

	again, err := a.handler.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	retired, err := a.handler.Retire(ctx, published.ID, again.Revision)
	require.NoError(t, err)

	require.Equal(t, published, again)
	require.Greater(t, retired.Revision, published.Revision)
	require.Equal(t, npcavatar.StatusRetired, a.loadStatus(t, ctx, a.resolve(t, ctx, registered.ID)))
}

func TestNPCAvatarHandler_RetireRejectsDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, retireErr := a.handler.Retire(ctx, registered.ID, registered.Revision)

	require.ErrorIs(t, retireErr, command.ErrInvalidNPCAvatarStatusTransition)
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
func TestNPCAvatarHandler_DeleteRejectsStaleRevisionAndNotDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)
	registered, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = a.handler.SetMindsets(ctx, registered.ID, registered.Revision, []uuid.UUID{a.publishedNPCMindset(t, ctx)})
	require.NoError(t, err)
	other, err := a.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := a.handler.Publish(ctx, other.ID, other.Revision)
	require.NoError(t, err)

	staleErr := a.handler.Delete(ctx, registered.ID, registered.Revision)
	notDraftErr := a.handler.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, notDraftErr, command.ErrNPCAvatarNotDraft)
}

func TestNPCAvatarHandler_RejectsUnknownNPCAvatar(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	a := newNPCAvatarTest(t, ctx)

	_, err := a.handler.Retire(ctx, uuid.New(), 0)

	require.ErrorIs(t, err, command.ErrNPCAvatarNotFound)
}

// NPC のアバターのコマンドのテストの道具。割り当てる NPC のデッキ・思考パターンも、それぞれのコマンドで作る
type npcAvatarTest struct {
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
	store, err := eventstore.New(registry, npcavatar.Types(), npcdeck.Types(), npcmindset.Types())
	require.NoError(t, err)
	npcAvatarIdentifier := identifier.New(registry, npcavatar.NewID)
	npcDeckIdentifier := identifier.New(registry, npcdeck.NewID)
	npcMindsetIdentifier := identifier.New(registry, npcmindset.NewID)
	getRules := func(context.Context) (gamerule.MatchSpec, error) { return gamerule.DefaultMatchSpec(), nil }
	return npcAvatarTest{
		store:       store,
		identifier:  npcAvatarIdentifier,
		deckIDs:     npcDeckIdentifier,
		mindsetIDs:  npcMindsetIdentifier,
		handler:     command.NewNPCAvatarHandler(store, npcAvatarIdentifier, npcDeckIdentifier, npcMindsetIdentifier, time.Now),
		npcDecks:    command.NewNPCDeckHandler(store, npcDeckIdentifier, identifier.New(registry, card.NewID), getRules, time.Now),
		npcMindsets: command.NewNPCMindsetHandler(store, npcMindsetIdentifier, time.Now),
	}
}

// 公開中の NPC のデッキ（中身は空。公開に条件は無い）を作り、公開 ID を返す
func (a npcAvatarTest) publishedNPCDeck(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	registered, err := a.npcDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = a.npcDecks.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	return registered.ID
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

// 読んだ後・判断の前にデッキを使用不可にするデッキの割り当て（読んでから保存するまでの間の変更を作る）
type retireBeforeDecidingNPCAvatar struct {
	npcavatar.SetDecksCommand
	retire func()
}

func (c retireBeforeDecidingNPCAvatar) Decide(state npcavatar.SetDecksState, now time.Time) ([]domain.Event, error) {
	c.retire()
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

func (a npcAvatarTest) loadStatus(t *testing.T, ctx context.Context, npcAvatarID npcavatar.ID) npcavatar.Status {
	t.Helper()
	state, _ := loadNPCAvatarState(t, ctx, a.store, npcavatar.PublishCommand{NPCAvatarID: npcAvatarID})
	registered, ok := state.Lifecycle.(npcavatar.Registered)
	require.True(t, ok)
	return registered.Status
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
