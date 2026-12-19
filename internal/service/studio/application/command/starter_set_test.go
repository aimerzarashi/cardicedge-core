package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestStarterSetHandler_RegisterMakesAnAvailableSetWithoutAssignmentsUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	name := uniqueRulesName()

	registered, err := s.handler.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	starterSetID := s.resolve(t, ctx, registered.ID)
	require.Empty(t, s.loadPresetDecks(t, ctx, starterSetID).PresetDeckIDs)
	require.Empty(t, s.loadUnlockBoards(t, ctx, starterSetID).BoardIDs)
	require.Empty(t, s.loadUnlockNPCAvatars(t, ctx, starterSetID).NPCAvatarIDs)
	require.Equal(t, master.PublishReference{Available: true}, s.loadReference(t, ctx, registered.ID))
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
func TestStarterSetHandler_SetUnlockPresetDecksReplacesTheDecksAndReorderKeepsTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	first, second, third := s.publishedPresetDeck(t, ctx), s.publishedPresetDeck(t, ctx), s.publishedPresetDeck(t, ctx)
	assigned, err := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{first, second})
	require.NoError(t, err)

	changed, err := s.handler.SetUnlockPresetDecks(ctx, assigned.ID, assigned.Revision, []uuid.UUID{third, second})
	require.NoError(t, err)
	reordered, reorderErr := s.handler.SetUnlockPresetDecks(ctx, changed.ID, changed.Revision, []uuid.UUID{third, second})

	require.NoError(t, reorderErr)
	require.Greater(t, changed.Revision, assigned.Revision)
	require.Equal(t, changed, reordered)
	require.Equal(t, s.presetDeckIDs(t, ctx, second, third), s.loadPresetDecks(t, ctx, s.resolve(t, ctx, registered.ID)).PresetDeckIDs)
}

// 持ち方は解放するプリセットデッキと同じ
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
func TestStarterSetHandler_SetUnlockPresetDecksRejectsInvalidInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	published := s.publishedPresetDeck(t, ctx)
	unavailable, err := s.presetDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, unavailableErr := s.presetDecks.ChangeAvailability(ctx, unavailable.ID, unavailable.Revision, "unavailable")
	require.NoError(t, unavailableErr)
	deleted, err := s.presetDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	require.NoError(t, s.presetDecks.Delete(ctx, deleted.ID, deleted.Revision))
	boardID := s.publishedBoard(t, ctx)
	tests := map[string]struct {
		presetDeckIDs []uuid.UUID
		want          []input.Error
	}{
		"duplicated":  {presetDeckIDs: []uuid.UUID{published, published}, want: []input.Error{&input.Duplicated{Field: "unlockPresetDeckIds.1"}}},
		"unknown":     {presetDeckIDs: []uuid.UUID{published, uuid.New()}, want: []input.Error{&input.NotFound{Field: "unlockPresetDeckIds.1"}}},
		"board":       {presetDeckIDs: []uuid.UUID{boardID}, want: []input.Error{&input.NotFound{Field: "unlockPresetDeckIds.0"}}},
		"deleted":     {presetDeckIDs: []uuid.UUID{published, deleted.ID}, want: []input.Error{&input.NotFound{Field: "unlockPresetDeckIds.1"}}},
		"unavailable": {presetDeckIDs: []uuid.UUID{unavailable.ID, published}, want: []input.Error{&input.Unavailable{Field: "unlockPresetDeckIds.0"}}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, tt.presetDeckIDs)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// ボード・NPC のアバターも、使用不可のものを新しく割り当てられない（項目名はそれぞれの入力の名前）
func TestStarterSetHandler_SetUnlockBoardsAndNPCAvatarsRejectUnavailable(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	unavailableBoard, err := s.boards.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, boardErr := s.boards.handler.ChangeAvailability(ctx, unavailableBoard.ID, unavailableBoard.Revision, "unavailable")
	require.NoError(t, boardErr)
	unavailableNPCAvatar, err := s.npcAvatars.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, npcAvatarErr := s.npcAvatars.handler.ChangeAvailability(ctx, unavailableNPCAvatar.ID, unavailableNPCAvatar.Revision, "unavailable")
	require.NoError(t, npcAvatarErr)

	_, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision, []uuid.UUID{unavailableBoard.ID})
	_, npcAvatarsErr := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{unavailableNPCAvatar.ID})

	require.Equal(t, input.Errors{&input.Unavailable{Field: "unlockBoardIds.0"}}, boardsErr)
	require.Equal(t, input.Errors{&input.Unavailable{Field: "unlockNpcAvatarIds.0"}}, npcAvatarsErr)
}

// 公開していないものも割り当てられる。割り当て済みのものは、その後に使用不可にしても外さずにほかを変えられる
// （使用可かを確かめるのは、新しく割り当てるものだけ）
func TestStarterSetHandler_SetUnlockPresetDecksAcceptsUnpublishedAndKeepsAnUnavailableDeckAlreadyAssigned(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	kept, err := s.presetDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	assigned, err := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{kept.ID})
	require.NoError(t, err)
	_, unavailableErr := s.presetDecks.ChangeAvailability(ctx, kept.ID, kept.Revision, "unavailable")
	require.NoError(t, unavailableErr)
	added := s.publishedPresetDeck(t, ctx)

	_, setErr := s.handler.SetUnlockPresetDecks(ctx, assigned.ID, assigned.Revision, []uuid.UUID{kept.ID, added})

	require.NoError(t, setErr)
	require.Equal(t, s.presetDeckIDs(t, ctx, kept.ID, added), s.loadPresetDecks(t, ctx, s.resolve(t, ctx, registered.ID)).PresetDeckIDs)
}

// 3 つの割り当てと名前は別のタグなので、互いの書き込みで画面の revision を古くしない。公開は今の姿をまるごと出すので、
// どれかが変わった後の古い revision では断る
func TestStarterSetHandler_AssignmentsAndNameDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	presetDeck, boardID, npcAvatar := s.publishedPresetDeck(t, ctx), s.publishedBoard(t, ctx), s.publishedNPCAvatar(t, ctx)

	_, presetDecksErr := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{presetDeck})
	_, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision, []uuid.UUID{boardID})
	_, npcAvatarsErr := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{npcAvatar})
	_, renameErr := s.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	_, publishErr := s.handler.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, presetDecksErr)
	require.NoError(t, boardsErr)
	require.NoError(t, npcAvatarsErr)
	require.NoError(t, renameErr)
	require.ErrorIs(t, publishErr, command.ErrRevisionConflict)
}

// 新しく割り当てるプリセットデッキが、読んでから保存するまでの間に使用不可になれば衝突し、読み直して使えないものとして断る
func TestStarterSetHandler_SetUnlockPresetDecksConflictsWithTheNewDeckMadeUnavailableBeforeSaving(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	starterSetID := s.resolve(t, ctx, registered.ID)
	presetDeck, err := s.presetDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	presetDeckIDs := s.presetDeckIDs(t, ctx, presetDeck.ID)
	cmd := starterset.SetUnlockPresetDecksCommand{StarterSetID: starterSetID, PresetDeckIDs: presetDeckIDs}

	interrupted := interruptedSetUnlockPresetDecks{SetUnlockPresetDecksCommand: cmd, interrupt: func() {
		_, unavailableErr := s.presetDecks.ChangeAvailability(ctx, presetDeck.ID, presetDeck.Revision, "unavailable")
		require.NoError(t, unavailableErr)
	}}

	_, saveErr := domain.ExecuteOnce(ctx, s.store, interrupted, time.Now())
	_, retried := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{presetDeck.ID})

	require.ErrorIs(t, saveErr, domain.ErrConflict)
	require.Empty(t, s.loadPresetDecks(t, ctx, starterSetID).PresetDeckIDs)
	invalid, ok := input.AsErrors(retried)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Unavailable{Field: "unlockPresetDeckIds.0"}}, []input.Error(invalid))
}

// 名前・割り当ては公開した後も変えられる（core#227 の決定 D）
func TestStarterSetHandler_SetUnlockPresetDecksAndRenameChangeThePublishedStarterSet(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	published := s.published(t, ctx)
	presetDeck := s.publishedPresetDeck(t, ctx)
	name := uniqueRulesName()

	changed, setErr := s.handler.SetUnlockPresetDecks(ctx, published.ID, published.Revision, []uuid.UUID{presetDeck})
	_, renameErr := s.handler.Rename(ctx, published.ID, changed.Revision, name)

	require.NoError(t, setErr)
	require.NoError(t, renameErr)
	starterSetID := s.resolve(t, ctx, published.ID)
	require.Equal(t, s.presetDeckIDs(t, ctx, presetDeck), s.loadPresetDecks(t, ctx, starterSetID).PresetDeckIDs)
	require.Equal(t, name, s.loadName(t, ctx, starterSetID, name).Current.String())
	require.Equal(t, master.PublishReference{Available: true, Published: true}, s.loadReference(t, ctx, published.ID))
}

// 公開は何度でもでき、そのたびに Snapshot を出す。使用可否と公開は互いに変えない
func TestStarterSetHandler_PublishIssuesASnapshotEveryTimeAndKeepsTheAvailability(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	published := s.published(t, ctx)

	again, err := s.handler.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	unavailable, err := s.handler.ChangeAvailability(ctx, published.ID, again.Revision, "unavailable")
	require.NoError(t, err)
	same, err := s.handler.ChangeAvailability(ctx, published.ID, unavailable.Revision, "unavailable")
	require.NoError(t, err)

	require.Greater(t, again.Revision, published.Revision)
	require.Greater(t, unavailable.Revision, again.Revision)
	require.Equal(t, unavailable, same)
	require.Equal(t, master.PublishReference{Published: true}, s.loadReference(t, ctx, published.ID))
}

// 満たしていない条件は、相手の名前と公開 ID を添えて、すべてまとめて返す
func TestStarterSetHandler_PublishReturnsEveryUnmetCondition(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	presetDeckName, boardName, npcAvatarName := uniqueRulesName(), uniqueRulesName(), uniqueRulesName()
	presetDeck, err := s.presetDecks.Register(ctx, presetDeckName)
	require.NoError(t, err)
	unpublishedBoard, err := s.boards.handler.Register(ctx, boardName)
	require.NoError(t, err)
	npcAvatar, err := s.npcAvatars.handler.Register(ctx, npcAvatarName)
	require.NoError(t, err)
	empty, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, presetDecksErr := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{presetDeck.ID})
	require.NoError(t, presetDecksErr)
	_, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision, []uuid.UUID{unpublishedBoard.ID})
	require.NoError(t, boardsErr)
	assigned, err := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{npcAvatar.ID})
	require.NoError(t, err)
	_, unavailableErr := s.presetDecks.ChangeAvailability(ctx, presetDeck.ID, presetDeck.Revision, "unavailable")
	require.NoError(t, unavailableErr)

	_, emptyErr := s.handler.Publish(ctx, empty.ID, empty.Revision)
	_, publishErr := s.handler.Publish(ctx, registered.ID, assigned.Revision)

	requireNotPublishable(t, emptyErr, command.AssignmentMissing{Kind: command.MasterKindPresetDeck})
	presetDeckReferences := []command.MasterReference{{Kind: command.MasterKindPresetDeck, ID: presetDeck.ID, Name: presetDeckName}}
	var refused *command.NotPublishableError
	require.ErrorAs(t, publishErr, &refused)
	require.ElementsMatch(t, []command.PublishProblem{
		command.ReferencesUnavailable{References: presetDeckReferences},
		command.ReferencesUnpublished{References: presetDeckReferences},
		command.ReferencesUnpublished{References: []command.MasterReference{
			{Kind: command.MasterKindBoard, ID: unpublishedBoard.ID, Name: boardName},
		}},
		command.ReferencesUnpublished{References: []command.MasterReference{
			{Kind: command.MasterKindNPCAvatar, ID: npcAvatar.ID, Name: npcAvatarName},
		}},
	}, refused.Problems)
}

// 公開しているスターターセットの数に上限は無い（どれを配るかは game が最新の Snapshot から決める。core#231）
func TestStarterSetHandler_PublishAllowsMoreThanOneStarterSet(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)

	first, second := s.published(t, ctx), s.published(t, ctx)

	require.Equal(t, master.PublishReference{Available: true, Published: true}, s.loadReference(t, ctx, first.ID))
	require.Equal(t, master.PublishReference{Available: true, Published: true}, s.loadReference(t, ctx, second.ID))
}

func TestStarterSetHandler_ChangeAvailabilityRejectsUnknownValue(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)

	_, err := s.handler.ChangeAvailability(ctx, uuid.New(), 0, "retired")

	require.Equal(t, input.Errors{&input.InvalidFormat{Field: "availability"}}, err)
}

// 削除すると以後の操作は、画面が削除の前に見た revision でも削除済みになり、名前はほかのスターターセットが使える
func TestStarterSetHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	name := uniqueRulesName()
	registered, err := s.handler.Register(ctx, name)
	require.NoError(t, err)

	require.NoError(t, s.handler.Delete(ctx, registered.ID, registered.Revision))
	_, renameErr := s.handler.Rename(ctx, registered.ID, registered.Revision, uniqueRulesName())
	_, presetDecksErr := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, nil)
	_, boardsErr := s.handler.SetUnlockBoards(ctx, registered.ID, registered.Revision, nil)
	_, npcAvatarsErr := s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, nil)
	_, publishErr := s.handler.Publish(ctx, registered.ID, registered.Revision)
	deleteErr := s.handler.Delete(ctx, registered.ID, registered.Revision)
	_, reuseErr := s.handler.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrStarterSetDeleted)
	require.ErrorIs(t, presetDecksErr, command.ErrStarterSetDeleted)
	require.ErrorIs(t, boardsErr, command.ErrStarterSetDeleted)
	require.ErrorIs(t, npcAvatarsErr, command.ErrStarterSetDeleted)
	require.ErrorIs(t, publishErr, command.ErrStarterSetDeleted)
	require.ErrorIs(t, deleteErr, command.ErrStarterSetDeleted)
	require.NoError(t, reuseErr)
}

// 削除は 3 つの割り当て・状態・名簿のすべての境界で比べる（どれかを変えた後に古い revision で消さない）
func TestStarterSetHandler_DeleteRejectsStaleRevisionAndPublished(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = s.handler.SetUnlockNPCAvatars(ctx, registered.ID, registered.Revision, []uuid.UUID{s.publishedNPCAvatar(t, ctx)})
	require.NoError(t, err)
	published := s.published(t, ctx)

	staleErr := s.handler.Delete(ctx, registered.ID, registered.Revision)
	publishedErr := s.handler.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, publishedErr, command.ErrStarterSetAlreadyPublished)
}

func TestStarterSetHandler_RejectsUnknownStarterSet(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	s := newStarterSetTest(t, ctx)

	_, err := s.handler.ChangeAvailability(ctx, uuid.New(), 0, "unavailable")

	require.ErrorIs(t, err, command.ErrStarterSetNotFound)
}

// スターターセットのコマンドのテストの道具。割り当てるプリセットデッキ・ボード・NPC のアバターも、それぞれのコマンドで作る
type starterSetTest struct {
	store                domain.EventStore
	identifier           domain.Identifier[starterset.ID]
	presetDeckIdentifier domain.Identifier[presetdeck.ID]
	boardIdentifier      domain.Identifier[board.ID]
	npcAvatarIdentifier  domain.Identifier[npcavatar.ID]
	handler              *command.StarterSetHandler
	presetDecks          *command.PresetDeckHandler
	boards               boardTest
	npcAvatars           npcAvatarTest
}

func newStarterSetTest(t *testing.T, ctx context.Context) starterSetTest {
	t.Helper()
	registry := loadRegistry(t, ctx)
	store := newMasterStore(t, registry)
	starterSetIdentifier := identifier.New(registry, starterset.NewID)
	presetDeckIdentifier := identifier.New(registry, presetdeck.NewID)
	boardIdentifier := identifier.New(registry, board.NewID)
	npcAvatarIdentifier := identifier.New(registry, npcavatar.NewID)
	npcAvatars := newNPCAvatarTest(t, ctx)
	return starterSetTest{
		store:                store,
		identifier:           starterSetIdentifier,
		presetDeckIdentifier: presetDeckIdentifier,
		boardIdentifier:      boardIdentifier,
		npcAvatarIdentifier:  npcAvatarIdentifier,
		handler:              command.NewStarterSetHandler(store, starterSetIdentifier, presetDeckIdentifier, boardIdentifier, npcAvatarIdentifier, time.Now),
		presetDecks:          npcAvatars.decks.presetDecks,
		boards:               newBoardTest(t, ctx, 1, 32),
		npcAvatars:           npcAvatars,
	}
}

func (s starterSetTest) publishedPresetDeck(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	return s.npcAvatars.decks.publishedPresetDeck(t, ctx, s.npcAvatars.cards[0], s.npcAvatars.cards[1]).ID
}

func (s starterSetTest) publishedBoard(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	return s.boards.published(t, ctx).ID
}

func (s starterSetTest) publishedNPCAvatar(t *testing.T, ctx context.Context) uuid.UUID {
	t.Helper()
	return s.npcAvatars.published(t, ctx).ID
}

// 公開したプリセットデッキを 1 つ割り当てて公開したスターターセット
func (s starterSetTest) published(t *testing.T, ctx context.Context) command.ChangedStarterSet {
	t.Helper()
	registered, err := s.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	assigned, err := s.handler.SetUnlockPresetDecks(ctx, registered.ID, registered.Revision, []uuid.UUID{s.publishedPresetDeck(t, ctx)})
	require.NoError(t, err)
	published, err := s.handler.Publish(ctx, registered.ID, assigned.Revision)
	require.NoError(t, err)
	return published
}

func (s starterSetTest) resolve(t *testing.T, ctx context.Context, publicID uuid.UUID) starterset.ID {
	t.Helper()
	starterSetID, err := s.identifier.Resolve(ctx, publicID)
	require.NoError(t, err)
	return starterSetID
}

func (s starterSetTest) presetDeckIDs(t *testing.T, ctx context.Context, publicIDs ...uuid.UUID) []presetdeck.ID {
	t.Helper()
	return resolveAll(t, ctx, s.presetDeckIdentifier, publicIDs)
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

// 読んだ後・判断の前に割り込まれる、解放するプリセットデッキの割り当て（読んでから保存するまでの間の変更を作る）
type interruptedSetUnlockPresetDecks struct {
	starterset.SetUnlockPresetDecksCommand
	interrupt func()
}

func (c interruptedSetUnlockPresetDecks) Decide(state starterset.SetUnlockPresetDecksState, now time.Time) ([]domain.Event, error) {
	c.interrupt()
	return c.SetUnlockPresetDecksCommand.Decide(state, now)
}

// コマンドと同じタグで読む（読むタグ・Evolve・revision のタグの最後の位置をそのまま使う）
func loadStarterSetState[S any](t *testing.T, ctx context.Context, store domain.EventStore, command domain.Command[S]) (S, int64) {
	t.Helper()
	loaded, err := store.Load(ctx, append(command.RevisionTags(), command.ReferenceTags()...)...)
	require.NoError(t, err)
	state, err := command.Evolve(loaded)
	require.NoError(t, err)
	return state, domain.LastPositionOf(command.RevisionTags(), loaded)
}

func (s starterSetTest) loadPresetDecks(t *testing.T, ctx context.Context, starterSetID starterset.ID) starterset.SetUnlockPresetDecksState {
	t.Helper()
	state, _ := loadStarterSetState(t, ctx, s.store, starterset.SetUnlockPresetDecksCommand{StarterSetID: starterSetID})
	return state
}

func (s starterSetTest) loadUnlockBoards(t *testing.T, ctx context.Context, starterSetID starterset.ID) starterset.SetUnlockBoardsState {
	t.Helper()
	state, _ := loadStarterSetState(t, ctx, s.store, starterset.SetUnlockBoardsCommand{StarterSetID: starterSetID})
	return state
}

func (s starterSetTest) loadUnlockNPCAvatars(
	t *testing.T, ctx context.Context, starterSetID starterset.ID,
) starterset.SetUnlockNPCAvatarsState {
	t.Helper()
	state, _ := loadStarterSetState(t, ctx, s.store, starterset.SetUnlockNPCAvatarsCommand{StarterSetID: starterSetID})
	return state
}

// スターターセットを参照するマスタは無いので、公開の判断に使う形はほかのリソースと違って自分では持たない
func (s starterSetTest) loadReference(t *testing.T, ctx context.Context, publicID uuid.UUID) master.PublishReference {
	t.Helper()
	starterSetID := s.resolve(t, ctx, publicID)
	loaded, err := s.store.Load(ctx, starterset.AvailabilityTag(starterSetID), starterset.PublicationTag(starterSetID))
	require.NoError(t, err)
	availability, err := starterset.EvolveAvailability(starterSetID, loaded)
	require.NoError(t, err)
	published, err := starterset.EvolvePublished(starterSetID, loaded)
	require.NoError(t, err)
	return master.PublishReference{Available: availability == master.AvailabilityAvailable, Published: published}
}

type loadedStarterSetName struct {
	Current  starterset.Name
	Position int64
}

func (s starterSetTest) loadName(t *testing.T, ctx context.Context, starterSetID starterset.ID, nameValue string) loadedStarterSetName {
	t.Helper()
	name, err := starterset.NewName(nameValue)
	require.NoError(t, err)
	state, position := loadStarterSetState(t, ctx, s.store, starterset.RenameCommand{StarterSetID: starterSetID, Name: name})
	return loadedStarterSetName{Current: state.Current, Position: position}
}
