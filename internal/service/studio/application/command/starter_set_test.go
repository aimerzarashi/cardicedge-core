package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestStarterSetHandler_RegisterMakesADraftWithoutAssignmentsUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	name := uniqueRulesName()

	registered, err := s.handler.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	starterSetID := s.resolve(t, ctx, registered.ID)
	require.Empty(t, s.loadGrantDecks(t, ctx, starterSetID).GrantDeckIDs)
	require.Empty(t, s.loadUnlockBoards(t, ctx, starterSetID).BoardIDs)
	require.Empty(t, s.loadUnlockNPCAvatars(t, ctx, starterSetID).NPCAvatarIDs)
	require.Equal(t, starterset.StatusDraft, s.loadLifecycle(t, ctx, starterSetID).Status)
	nameState := s.loadName(t, ctx, starterSetID, name)
	require.Equal(t, name, nameState.Current.String())
	require.Equal(t, nameState.Position, registered.Revision)
}

func TestStarterSetHandler_RegisterRejectsNameInUseAndInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	name := uniqueRulesName()
	_, err := s.handler.Register(ctx, name)
	require.NoError(t, err)

	_, usedErr := s.handler.Register(ctx, name)
	_, blankErr := s.handler.Register(ctx, " ")
	_, longErr := s.handler.Register(ctx, "123456789012345678901")

	require.ErrorIs(t, usedErr, command.ErrStarterSetNameAlreadyInUse)
	require.Equal(t, input.Errors{&input.Required{Field: "name"}}, blankErr)
	require.Equal(t, input.Errors{&input.TooLong{Field: "name", Max: starterset.MaxNameLength}}, longErr)
}

func TestStarterSetHandler_RenameReleasesThePreviousName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	previous, next := uniqueRulesName(), uniqueRulesName()
	registered, err := s.handler.Register(ctx, previous)
	require.NoError(t, err)

	renamed, err := s.handler.Rename(ctx, registered.ID, registered.Revision, next)
	require.NoError(t, err)
	_, reuseErr := s.handler.Register(ctx, previous)

	require.Greater(t, renamed.Revision, registered.Revision)
	require.NoError(t, reuseErr)
	require.Equal(t, next, s.loadName(t, ctx, s.resolve(t, ctx, registered.ID), next).Current.String())
}

func TestStarterSetHandler_RenameRejectsNameInUseAndStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	used := uniqueRulesName()
	_, err := s.handler.Register(ctx, used)
	require.NoError(t, err)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = s.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	require.NoError(t, err)

	_, usedErr := s.handler.Rename(ctx, registered.ID, registered.Revision+100, used)
	_, staleErr := s.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())

	require.ErrorIs(t, usedErr, command.ErrStarterSetNameAlreadyInUse)
	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// 一覧の順は割り当てた順（残ったもの → 新しいもの）で、並べ替えだけでは変わらない
func TestStarterSetHandler_SetGrantDecksReplacesTheDecksAndReorderKeepsTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	first, second, third := s.publishedGrantDeck(t, ctx), s.publishedGrantDeck(t, ctx), s.publishedGrantDeck(t, ctx)
	assigned, err := s.handler.SetGrantDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{first, second})
	require.NoError(t, err)

	changed, err := s.handler.SetGrantDecks(ctx, assigned.ID, assigned.Revision, []uuid.UUID{third, second})
	require.NoError(t, err)
	reordered, reorderErr := s.handler.SetGrantDecks(ctx, changed.ID, changed.Revision, []uuid.UUID{third, second})

	require.NoError(t, reorderErr)
	require.Greater(t, changed.Revision, assigned.Revision)
	require.Equal(t, changed, reordered)
	require.Equal(t, s.grantDeckIDs(t, ctx, second, third), s.loadGrantDecks(t, ctx, s.resolve(t, ctx, registered.ID)).GrantDeckIDs)
}

// 持ち方は配るデッキと同じ
func TestStarterSetHandler_SetUnlockBoardsAndNPCAvatarsReplaceTheAssignments(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	firstBoard, secondBoard := s.publishedBoard(t, ctx), s.publishedBoard(t, ctx)
	npcAvatar := s.publishedNPCAvatar(t, ctx)

	boards, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision, []uuid.UUID{secondBoard, firstBoard})
	npcAvatars, npcAvatarsErr := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{npcAvatar})

	require.NoError(t, boardsErr)
	require.NoError(t, npcAvatarsErr)
	require.Greater(t, boards.Revision, registered.Revision)
	require.Greater(t, npcAvatars.Revision, boards.Revision)
	starterSetID := s.resolve(t, ctx, registered.ID)
	require.Equal(t, s.boardIDs(t, ctx, secondBoard, firstBoard), s.loadUnlockBoards(t, ctx, starterSetID).BoardIDs)
	require.Equal(t, s.npcAvatarIDs(t, ctx, npcAvatar), s.loadUnlockNPCAvatars(t, ctx, starterSetID).NPCAvatarIDs)
}

// 削除したものは識別子が残っても「無い」にする。ほかの種類の ID も「無い」
func TestStarterSetHandler_SetGrantDecksRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published := s.publishedGrantDeck(t, ctx)
	draft, err := s.grantDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	deleted, err := s.grantDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	require.NoError(t, s.grantDecks.Delete(ctx, deleted.ID, deleted.Revision))
	boardID := s.publishedBoard(t, ctx)
	tests := map[string]struct {
		grantDeckIDs []uuid.UUID
		want         []input.Error
	}{
		"duplicated": {grantDeckIDs: []uuid.UUID{published, published}, want: []input.Error{&input.Duplicated{Field: "grantDeckIds.1"}}},
		"unknown":    {grantDeckIDs: []uuid.UUID{published, uuid.New()}, want: []input.Error{&input.NotFound{Field: "grantDeckIds.1"}}},
		"board":      {grantDeckIDs: []uuid.UUID{boardID}, want: []input.Error{&input.NotFound{Field: "grantDeckIds.0"}}},
		"deleted":    {grantDeckIDs: []uuid.UUID{published, deleted.ID}, want: []input.Error{&input.NotFound{Field: "grantDeckIds.1"}}},
		"draft":      {grantDeckIDs: []uuid.UUID{draft.ID, published}, want: []input.Error{&input.Unavailable{Field: "grantDeckIds.0"}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := s.handler.SetGrantDecks(ctx, registered.ID, registered.Revision, tt.grantDeckIDs)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// ボード・NPC のアバターも、準備中のものを新しく割り当てられない（項目名はそれぞれの入力の名前）
func TestStarterSetHandler_SetUnlockBoardsAndNPCAvatarsRejectDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	draftBoard, err := s.boards.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	draftNPCAvatar, err := s.npcAvatars.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision, []uuid.UUID{draftBoard.ID})
	_, npcAvatarsErr := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{draftNPCAvatar.ID})

	require.Equal(t, input.Errors{&input.Unavailable{Field: "unlockBoardIds.0"}}, boardsErr)
	require.Equal(t, input.Errors{&input.Unavailable{Field: "unlockNpcAvatarIds.0"}}, npcAvatarsErr)
}

// 割り当て済みのものは、その後に使用不可にしても外さずにほかを変えられる（確かめるのは新しく割り当てるものだけ）
func TestStarterSetHandler_SetGrantDecksKeepsARetiredDeckAlreadyAssigned(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	kept, err := s.grantDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	keptPublished, err := s.grantDecks.Publish(ctx, kept.ID, kept.Revision)
	require.NoError(t, err)
	assigned, err := s.handler.SetGrantDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{kept.ID})
	require.NoError(t, err)
	_, err = s.grantDecks.Retire(ctx, kept.ID, keptPublished.Revision)
	require.NoError(t, err)
	added := s.publishedGrantDeck(t, ctx)

	_, setErr := s.handler.SetGrantDecks(ctx, assigned.ID, assigned.Revision, []uuid.UUID{kept.ID, added})

	require.NoError(t, setErr)
	require.Equal(t, s.grantDeckIDs(t, ctx, kept.ID, added), s.loadGrantDecks(t, ctx, s.resolve(t, ctx, registered.ID)).GrantDeckIDs)
}

// 3 つの割り当て・名前・ライフサイクルの状態は別の境界なので、互いの書き込みで画面の revision を古くしない
func TestStarterSetHandler_AssignmentsNameAndLifecycleDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	grantDeck, boardID, npcAvatar := s.publishedGrantDeck(t, ctx), s.publishedBoard(t, ctx), s.publishedNPCAvatar(t, ctx)

	_, publishErr := s.handler.Publish(ctx, registered.ID, registered.Revision)
	_, grantDecksErr := s.handler.SetGrantDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{grantDeck})
	_, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision, []uuid.UUID{boardID})
	_, npcAvatarsErr := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{npcAvatar})
	_, renameErr := s.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())

	require.NoError(t, publishErr)
	require.NoError(t, grantDecksErr)
	require.NoError(t, boardsErr)
	require.NoError(t, npcAvatarsErr)
	require.NoError(t, renameErr)
}

// 新しく割り当てる配布デッキが、読んでから保存するまでの間に使用不可になれば衝突し、読み直して使えないものとして断る
func TestStarterSetHandler_SetGrantDecksConflictsWithTheNewDeckRetiredBeforeSaving(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	starterSetID := s.resolve(t, ctx, registered.ID)
	grantDeck, err := s.grantDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	grantDeckPublished, err := s.grantDecks.Publish(ctx, grantDeck.ID, grantDeck.Revision)
	require.NoError(t, err)
	grantDeckIDs := s.grantDeckIDs(t, ctx, grantDeck.ID)
	cmd := starterset.StarterSetSetGrantDecksCommand{StarterSetID: starterSetID, GrantDeckIDs: grantDeckIDs}

	_, saveErr := boundary.ExecuteOnce(
		ctx, s.store, starterset.StarterSetSetGrantDecksBoundary(starterSetID, grantDeckIDs),
		func(state starterset.StarterSetSetGrantDecksState) ([]domain.Event, error) {
			_, retireErr := s.grantDecks.Retire(ctx, grantDeck.ID, grantDeckPublished.Revision)
			require.NoError(t, retireErr)
			return starterset.DecideStarterSetSetGrantDecks(state, cmd, time.Now())
		},
	)
	_, retried := s.handler.SetGrantDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{grantDeck.ID})

	require.ErrorIs(t, saveErr, domain.ErrConflict)
	require.Empty(t, s.loadGrantDecks(t, ctx, starterSetID).GrantDeckIDs)
	invalid, ok := input.AsErrors(retried)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Unavailable{Field: "grantDeckIds.0"}}, []input.Error(invalid))
}

// 名前・割り当ては状態によらず変えられ、状態は公開中のまま（core#227 の決定 D）
func TestStarterSetHandler_SetGrantDecksAndRenameChangeThePublishedStarterSet(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := s.handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	grantDeck := s.publishedGrantDeck(t, ctx)
	name := uniqueRulesName()

	changed, setErr := s.handler.SetGrantDecks(ctx, published.ID, published.Revision, []uuid.UUID{grantDeck})
	_, renameErr := s.handler.Rename(ctx, published.ID, changed.Revision, name)

	require.NoError(t, setErr)
	require.NoError(t, renameErr)
	starterSetID := s.resolve(t, ctx, registered.ID)
	require.Equal(t, s.grantDeckIDs(t, ctx, grantDeck), s.loadGrantDecks(t, ctx, starterSetID).GrantDeckIDs)
	require.Equal(t, name, s.loadName(t, ctx, starterSetID, name).Current.String())
	require.Equal(t, starterset.StatusPublished, s.loadLifecycle(t, ctx, starterSetID).Status)
}

// 公開に満たす中身の条件は無く、配るデッキが無くても公開できる（core#227 の決定 H）
func TestStarterSetHandler_PublishAndRetireMoveTheStatusWithoutAssignments(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := s.handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)

	again, err := s.handler.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	retired, err := s.handler.Retire(ctx, published.ID, again.Revision)
	require.NoError(t, err)

	require.Equal(t, published, again)
	require.Greater(t, retired.Revision, published.Revision)
	require.Equal(t, starterset.StatusRetired, s.loadLifecycle(t, ctx, s.resolve(t, ctx, registered.ID)).Status)
}

// 公開中は同時に 1 つまでで、2 つ目は上限の値つきで断る。今のものを使用不可にすれば、ほかのものを公開できる（core#227 の決定 J）
func TestStarterSetHandler_PublishAllowsOnlyOnePublishedStarterSet(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	first, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	second, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	firstPublished, err := s.handler.Publish(ctx, first.ID, first.Revision)
	require.NoError(t, err)

	_, limitErr := s.handler.Publish(ctx, second.ID, second.Revision)
	_, err = s.handler.Retire(ctx, first.ID, firstPublished.Revision)
	require.NoError(t, err)
	_, republishErr := s.handler.Publish(ctx, second.ID, second.Revision)

	require.ErrorIs(t, limitErr, command.ErrStarterSetLimitReached)
	var limitReached *command.LimitReachedError
	require.ErrorAs(t, limitErr, &limitReached)
	require.Equal(t, starterset.MaxPublished, limitReached.Max)
	require.NoError(t, republishErr)
}

// 比べる位置はこのセットのライフサイクルの状態だけで、ほかのセットの公開・使用不可では画面の revision が古くならない
func TestStarterSetHandler_PublishIgnoresOtherStarterSetsForTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	other, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	otherPublished, err := s.handler.Publish(ctx, other.ID, other.Revision)
	require.NoError(t, err)
	_, err = s.handler.Retire(ctx, other.ID, otherPublished.Revision)
	require.NoError(t, err)

	_, publishErr := s.handler.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, publishErr)
}

func TestStarterSetHandler_RetireRejectsDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, retireErr := s.handler.Retire(ctx, registered.ID, registered.Revision)

	require.ErrorIs(t, retireErr, command.ErrInvalidStarterSetStatusTransition)
}

// 削除すると以後の操作は見つからないになり、名前はほかのスターターセットが使える
func TestStarterSetHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	name := uniqueRulesName()
	registered, err := s.handler.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, s.handler.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := s.handler.Rename(ctx, registered.ID, registered.Revision+100, uniqueRulesName())
	_, grantDecksErr := s.handler.SetGrantDecks(ctx, registered.ID, registered.Revision+100, nil)
	_, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision+100, nil)
	_, npcAvatarsErr := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision+100, nil)
	_, publishErr := s.handler.Publish(ctx, registered.ID, registered.Revision+100)
	deleteErr := s.handler.Delete(ctx, registered.ID, registered.Revision+100)
	_, reuseErr := s.handler.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrStarterSetNotFound)
	require.ErrorIs(t, grantDecksErr, command.ErrStarterSetNotFound)
	require.ErrorIs(t, boardsErr, command.ErrStarterSetNotFound)
	require.ErrorIs(t, npcAvatarsErr, command.ErrStarterSetNotFound)
	require.ErrorIs(t, publishErr, command.ErrStarterSetNotFound)
	require.ErrorIs(t, deleteErr, command.ErrStarterSetNotFound)
	require.NoError(t, reuseErr)
}

// 削除は 3 つの割り当て・状態・名簿のすべての境界で比べる（どれかを変えた後に古い revision で消さない）
func TestStarterSetHandler_DeleteRejectsStaleRevisionAndNotDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{s.publishedNPCAvatar(t, ctx)})
	require.NoError(t, err)
	other, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published, err := s.handler.Publish(ctx, other.ID, other.Revision)
	require.NoError(t, err)

	staleErr := s.handler.Delete(ctx, registered.ID, registered.Revision)
	notDraftErr := s.handler.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, notDraftErr, command.ErrStarterSetNotDraft)
}

func TestStarterSetHandler_RejectsUnknownStarterSet(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)

	_, err := s.handler.Retire(ctx, uuid.New(), 0)

	require.ErrorIs(t, err, command.ErrStarterSetNotFound)
}

// スターターセットのコマンドのテストの道具。割り当てる配布デッキ・ボード・NPC のアバターも、それぞれのコマンドで作る
type starterSetTest struct {
	store               domain.EventStore
	identifier          domain.Identifier[starterset.ID]
	grantDeckIdentifier domain.Identifier[grantdeck.ID]
	boardIdentifier     domain.Identifier[board.ID]
	npcAvatarIdentifier domain.Identifier[npcavatar.ID]
	handler             *command.StarterSetHandler
	grantDecks          *command.GrantDeckHandler
	boards              *command.BoardHandler
	npcAvatars          *command.NPCAvatarHandler
}

func newStarterSetTest(t *testing.T, ctx context.Context) starterSetTest {
	t.Helper()
	registry := loadRegistry(t, ctx)
	store, err := eventstore.New(registry, starterset.Types(), grantdeck.Types(), board.Types(), npcavatar.Types())
	require.NoError(t, err)
	starterSetIdentifier := identifier.New(registry, starterset.NewID)
	grantDeckIdentifier := identifier.New(registry, grantdeck.NewID)
	boardIdentifier := identifier.New(registry, board.NewID)
	npcAvatarIdentifier := identifier.New(registry, npcavatar.NewID)
	getMatchSpec := func(context.Context) (gamerule.MatchSpec, error) { return gamerule.DefaultMatchSpec(), nil }
	getBoardSpec := func(context.Context) (studiorule.BoardSpec, error) { return studiorule.DefaultBoardSpec(), nil }
	return starterSetTest{
		store:               store,
		identifier:          starterSetIdentifier,
		grantDeckIdentifier: grantDeckIdentifier,
		boardIdentifier:     boardIdentifier,
		npcAvatarIdentifier: npcAvatarIdentifier,
		handler:             command.NewStarterSetHandler(store, starterSetIdentifier, grantDeckIdentifier, boardIdentifier, npcAvatarIdentifier, time.Now),
		grantDecks:          command.NewGrantDeckHandler(store, grantDeckIdentifier, identifier.New(registry, card.NewID), getMatchSpec, time.Now),
		boards:              command.NewBoardHandler(store, boardIdentifier, getBoardSpec, time.Now),
		npcAvatars: command.NewNPCAvatarHandler(
			store, npcAvatarIdentifier, identifier.New(registry, npcdeck.NewID), identifier.New(registry, npcmindset.NewID), time.Now,
		),
	}
}

// 公開中の配布デッキ（中身は空。公開に条件は無い）を作り、公開 ID を返す
func (s starterSetTest) publishedGrantDeck(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	registered, err := s.grantDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = s.grantDecks.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	return registered.ID
}

// 公開中のボード（登録したときのレイアウトのまま。公開に条件は無い）を作り、公開 ID を返す
func (s starterSetTest) publishedBoard(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	registered, err := s.boards.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = s.boards.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	return registered.ID
}

// 公開中の NPC のアバター（割り当ては空。公開に条件は無い）を作り、公開 ID を返す
func (s starterSetTest) publishedNPCAvatar(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	registered, err := s.npcAvatars.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = s.npcAvatars.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	return registered.ID
}

func (s starterSetTest) resolve(t *testing.T, ctx context.Context, publicID uuid.UUID) starterset.ID {
	t.Helper()
	starterSetID, err := s.identifier.Resolve(ctx, publicID)
	require.NoError(t, err)
	return starterSetID
}

func (s starterSetTest) grantDeckIDs(t *testing.T, ctx context.Context, publicIDs ...uuid.UUID) []grantdeck.ID {
	t.Helper()
	return resolveAll(t, ctx, s.grantDeckIdentifier, publicIDs)
}

func (s starterSetTest) boardIDs(t *testing.T, ctx context.Context, publicIDs ...uuid.UUID) []board.ID {
	t.Helper()
	return resolveAll(t, ctx, s.boardIdentifier, publicIDs)
}

func (s starterSetTest) npcAvatarIDs(t *testing.T, ctx context.Context, publicIDs ...uuid.UUID) []npcavatar.ID {
	t.Helper()
	return resolveAll(t, ctx, s.npcAvatarIdentifier, publicIDs)
}

func resolveAll[I domain.ID](t *testing.T, ctx context.Context, ids domain.Identifier[I], publicIDs []uuid.UUID) []I {
	t.Helper()
	resolved := make([]I, len(publicIDs))
	for i, publicID := range publicIDs {
		id, err := ids.Resolve(ctx, publicID)
		require.NoError(t, err)
		resolved[i] = id
	}
	return resolved
}

// コマンドと同じ境界で読む（境界が読むタグ・Evolve・対象の位置をそのまま使う）
func loadStarterSetBoundary[S any](t *testing.T, ctx context.Context, store domain.EventStore, b domain.Boundary[S]) (S, int64) {
	t.Helper()
	loaded, err := store.Load(ctx, b.Tags()...)
	require.NoError(t, err)
	state, err := b.Evolve(loaded)
	require.NoError(t, err)
	return state, b.Position(loaded)
}

func (s starterSetTest) loadGrantDecks(t *testing.T, ctx context.Context, starterSetID starterset.ID) starterset.StarterSetSetGrantDecksState {
	t.Helper()
	state, _ := loadStarterSetBoundary(t, ctx, s.store, starterset.StarterSetSetGrantDecksBoundary(starterSetID, nil))
	return state
}

func (s starterSetTest) loadUnlockBoards(t *testing.T, ctx context.Context, starterSetID starterset.ID) starterset.StarterSetSetUnlockBoardsState {
	t.Helper()
	state, _ := loadStarterSetBoundary(t, ctx, s.store, starterset.StarterSetSetUnlockBoardsBoundary(starterSetID, nil))
	return state
}

func (s starterSetTest) loadUnlockNPCAvatars(
	t *testing.T, ctx context.Context, starterSetID starterset.ID,
) starterset.StarterSetSetUnlockNPCAvatarsState {
	t.Helper()
	state, _ := loadStarterSetBoundary(t, ctx, s.store, starterset.StarterSetSetUnlockNPCAvatarsBoundary(starterSetID, nil))
	return state
}

func (s starterSetTest) loadLifecycle(t *testing.T, ctx context.Context, starterSetID starterset.ID) starterset.StarterSetPublishState {
	t.Helper()
	state, _ := loadStarterSetBoundary(t, ctx, s.store, starterset.StarterSetPublishBoundary(starterSetID))
	return state
}

type loadedStarterSetName struct {
	Current  starterset.Name
	Position int64
}

func (s starterSetTest) loadName(t *testing.T, ctx context.Context, starterSetID starterset.ID, nameValue string) loadedStarterSetName {
	t.Helper()
	name, err := starterset.NewName(nameValue)
	require.NoError(t, err)
	state, position := loadStarterSetBoundary(t, ctx, s.store, starterset.StarterSetRenameBoundary(starterSetID, name))
	return loadedStarterSetName{Current: state.Current, Position: position}
}
