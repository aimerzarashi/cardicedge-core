package command

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type StarterSetHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[starterset.ID]
	// 割り当てる配布デッキ・ボード・NPC のアバターの公開 ID を引く。ほかの種類の ID は引けないので、種類の違いも「無い」になる
	grantDecks domain.Identifier[grantdeck.ID]
	boards     domain.Identifier[board.ID]
	npcAvatars domain.Identifier[npcavatar.ID]
	now        func() time.Time
}

func NewStarterSetHandler(
	store domain.EventStore,
	identifier domain.Identifier[starterset.ID],
	grantDecks domain.Identifier[grantdeck.ID],
	boards domain.Identifier[board.ID],
	npcAvatars domain.Identifier[npcavatar.ID],
	now func() time.Time,
) *StarterSetHandler {
	return &StarterSetHandler{store: store, identifier: identifier, grantDecks: grantDecks, boards: boards, npcAvatars: npcAvatars, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（理由は ChangedNPCDeck と同じ）
type ChangedStarterSet struct {
	ID       uuid.UUID
	Revision int64
}

// 準備中のスターターセットを、配るデッキ・解放するボード・解放する NPC のアバターが空のまま作る。操作した人は context のオペレーター。
// 入力の誤りは input.Errors、使われている名前（状態によらず、すべてのスターターセットの中で）なら ErrStarterSetNameAlreadyInUse。
// revision は保存した最後のイベント（名前の登録）の位置（理由は NPCDeckHandler.Register と同じ）
func (c *StarterSetHandler) Register(ctx context.Context, nameValue string) (ChangedStarterSet, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStarterSet{}, ErrNotOperator
	}
	name, invalid := newStarterSetName("name", nameValue)
	if invalid != nil {
		return ChangedStarterSet{}, input.Errors{invalid}
	}
	// 名前のタグで衝突したら読み直して判断し直す（理由は CardHandler.register と同じ）
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedStarterSet, error) {
		return c.registerOnce(ctx, operatorID, name)
	})
	if errors.Is(err, starterset.ErrNameAlreadyRegistered) {
		return ChangedStarterSet{}, ErrStarterSetNameAlreadyInUse
	}
	return registered, err
}

func (c *StarterSetHandler) registerOnce(ctx context.Context, operatorID operator.ID, name starterset.Name) (ChangedStarterSet, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ。持ち主のタグは読まない（これから発行する ID なので、イベントは無い）
	loaded, err := c.store.Load(ctx, starterset.StarterSetNameTag(name))
	if err != nil {
		return ChangedStarterSet{}, err
	}
	now := c.now()
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedStarterSet, error) {
		starterSetID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return ChangedStarterSet{}, err
		}
		nameState, err := starterset.EvolveStarterSetName(starterSetID, name, loaded)
		if err != nil {
			return ChangedStarterSet{}, err
		}
		setState := starterset.StarterSetInitialState(starterSetID)
		registered, err := starterset.DecideStarterSetRegister(setState, starterset.StarterSetRegisterCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
		if err != nil {
			return ChangedStarterSet{}, err
		}
		nameRegistered, err := starterset.DecideStarterSetNameRegister(nameState, starterset.StarterSetNameRegisterCommand{StarterSetID: starterSetID, Name: name}, now)
		if err != nil {
			return ChangedStarterSet{}, err
		}
		versions, err := domain.MergeVersions(setState, nameState)
		if err != nil {
			return ChangedStarterSet{}, err
		}
		saved, err := c.store.Save(ctx, domain.SaveCondition{Write: versions}, append(registered, nameRegistered...))
		if err != nil {
			return ChangedStarterSet{}, err
		}
		return ChangedStarterSet{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
	})
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrStarterSetNotFound、その時点より後に、操作が読む境界で
// このスターターセットが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前・同じ割り当て等）は revision を進めない。
// 名前・割り当ては状態によらず変えられる（core#227 の決定 D。ライフサイクルの状態をほかの情報と依存させないため）

// 名前を変える。入力の誤りは input.Errors、ほかのスターターセットが使っている名前は ErrStarterSetNameAlreadyInUse。
// 書くのは名簿のタグだけなので、割り当て・状態の変更とは衝突しない
func (c *StarterSetHandler) Rename(ctx context.Context, id uuid.UUID, revision int64, nameValue string) (ChangedStarterSet, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStarterSet{}, ErrNotOperator
	}
	name, invalid := newStarterSetName("name", nameValue)
	if invalid != nil {
		return ChangedStarterSet{}, input.Errors{invalid}
	}
	starterSetID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.StarterSetName(starterSetID, name), revision, func(state starterset.StarterSetNameState) ([]domain.Event, error) {
		return starterset.DecideStarterSetNameChange(state, starterset.StarterSetNameChangeCommand{StarterSetID: starterSetID, Name: name, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 配るデッキの一覧を grantDeckIDs（配布デッキの公開 ID）に置き換える。一覧は 0 件でもよく（配るデッキが要るかは配布の流れが使うときに
// 確かめる。core#227 の決定 H）、件数の上限は持たない（NPCAvatarHandler.SetDecks と同じ）。入力の誤りはまとめて input.Errors で返す。
// 項目名は grantDeckIds.<番号>（同じデッキの 2 つ目以降は input.Duplicated、無い・削除した・配布デッキでないものは input.NotFound、
// 新しく割り当てるもので公開中でないものは input.Unavailable）。同じデッキの集まりなら（順番だけ違っても）変えずに成功する。
// 書くのは配るデッキのタグだけなので、ほかの割り当て・名前・状態の変更とは衝突しない
func (c *StarterSetHandler) SetGrantDecks(ctx context.Context, id uuid.UUID, revision int64, grantDeckIDs []uuid.UUID) (ChangedStarterSet, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStarterSet{}, ErrNotOperator
	}
	ids, err := parseAssignments(ctx, "grantDeckIds", c.grantDecks, grantDeckIDs)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	starterSetID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.StarterSetGrantDecks(starterSetID), revision, func(state starterset.StarterSetGrantDecks) ([]domain.Event, error) {
		if err := requirePublished(ctx, "grantDeckIds", state.GrantDeckIDs, ids, c.grantDeckAvailability); err != nil {
			return nil, err
		}
		return starterset.DecideStarterSetSetGrantDecks(state, starterset.StarterSetSetGrantDecksCommand{GrantDeckIDs: ids, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 解放するボードの一覧を boardIDs（ボードの公開 ID）に置き換える。作りと誤りは SetGrantDecks と同じで、項目名は unlockBoardIds.<番号>
func (c *StarterSetHandler) SetUnlockBoards(ctx context.Context, id uuid.UUID, revision int64, boardIDs []uuid.UUID) (ChangedStarterSet, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStarterSet{}, ErrNotOperator
	}
	ids, err := parseAssignments(ctx, "unlockBoardIds", c.boards, boardIDs)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	starterSetID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.StarterSetUnlockBoards(starterSetID), revision, func(state starterset.StarterSetUnlockBoards) ([]domain.Event, error) {
		if err := requirePublished(ctx, "unlockBoardIds", state.BoardIDs, ids, c.boardAvailability); err != nil {
			return nil, err
		}
		return starterset.DecideStarterSetSetUnlockBoards(state, starterset.StarterSetSetUnlockBoardsCommand{BoardIDs: ids, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 解放する NPC のアバターの一覧を npcAvatarIDs（NPC のアバターの公開 ID）に置き換える。作りと誤りは SetGrantDecks と同じで、
// 項目名は unlockNpcAvatarIds.<番号>
func (c *StarterSetHandler) SetUnlockNPCAvatars(ctx context.Context, id uuid.UUID, revision int64, npcAvatarIDs []uuid.UUID) (ChangedStarterSet, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStarterSet{}, ErrNotOperator
	}
	ids, err := parseAssignments(ctx, "unlockNpcAvatarIds", c.npcAvatars, npcAvatarIDs)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	starterSetID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.StarterSetUnlockNPCAvatars(starterSetID), revision, func(state starterset.StarterSetUnlockNPCAvatars) ([]domain.Event, error) {
		if err := requirePublished(ctx, "unlockNpcAvatarIds", state.NPCAvatarIDs, ids, c.npcAvatarAvailability); err != nil {
			return nil, err
		}
		return starterset.DecideStarterSetSetUnlockNPCAvatars(state, starterset.StarterSetSetUnlockNPCAvatarsCommand{NPCAvatarIDs: ids, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 1 つずつ読む理由は NPCAvatarHandler.npcDeckAvailability と同じ
func (c *StarterSetHandler) grantDeckAvailability(ctx context.Context, grantDeckID grantdeck.ID) (availability, error) {
	loaded, err := c.store.Load(ctx, grantdeck.GrantDeckLifecycleTag(grantDeckID))
	if err != nil {
		return availability{}, err
	}
	state, err := grantdeck.EvolveGrantDeckLifecycle(grantdeck.GrantDeckLifecycleInitialState(grantDeckID), loaded)
	if err != nil {
		return availability{}, err
	}
	lifecycle, ok := state.(grantdeck.GrantDeckLifecycle)
	if !ok {
		return availability{}, nil
	}
	return availability{exists: true, published: lifecycle.Status == grantdeck.StatusPublished}, nil
}

// 1 つずつ読む理由は NPCAvatarHandler.npcDeckAvailability と同じ
func (c *StarterSetHandler) boardAvailability(ctx context.Context, boardID board.ID) (availability, error) {
	loaded, err := c.store.Load(ctx, board.BoardLifecycleTag(boardID))
	if err != nil {
		return availability{}, err
	}
	state, err := board.EvolveBoardLifecycle(board.BoardLifecycleInitialState(boardID), loaded)
	if err != nil {
		return availability{}, err
	}
	lifecycle, ok := state.(board.BoardLifecycle)
	if !ok {
		return availability{}, nil
	}
	return availability{exists: true, published: lifecycle.Status == board.StatusPublished}, nil
}

// 1 つずつ読む理由は NPCAvatarHandler.npcDeckAvailability と同じ
func (c *StarterSetHandler) npcAvatarAvailability(ctx context.Context, npcAvatarID npcavatar.ID) (availability, error) {
	loaded, err := c.store.Load(ctx, npcavatar.NPCAvatarLifecycleTag(npcAvatarID))
	if err != nil {
		return availability{}, err
	}
	state, err := npcavatar.EvolveNPCAvatarLifecycle(npcavatar.NPCAvatarLifecycleInitialState(npcAvatarID), loaded)
	if err != nil {
		return availability{}, err
	}
	lifecycle, ok := state.(npcavatar.NPCAvatarLifecycle)
	if !ok {
		return availability{}, nil
	}
	return availability{exists: true, published: lifecycle.Status == npcavatar.StatusPublished}, nil
}

// 公開中にする（使用不可からの公開し直しも）。公開に満たす中身の条件は無い（core#227 の決定 H）。公開中は同時に
// starterset.MaxPublished までで、ほかのセットが公開中なら ErrStarterSetLimitReached（上限の値は LimitReachedError）。
// 入れ替えは今のセットを使用不可にしてから（古いセットを自動で使用不可にすると、1 つの操作で 2 つのセットを変えるため）。
// すでに公開中なら変えずに成功する
func (c *StarterSetHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedStarterSet, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStarterSet{}, ErrNotOperator
	}
	changed, err := c.changePublishing(ctx, id, revision, func(state boundary.StarterSetPublishingState) ([]domain.Event, error) {
		return starterset.DecideStarterSetPublish(state.Lifecycle, state.Publication, starterset.StarterSetPublishCommand{PublishedByOperatorID: operatorID}, c.now())
	})
	if errors.Is(err, starterset.ErrLimitReached) {
		return ChangedStarterSet{}, &LimitReachedError{reason: ErrStarterSetLimitReached, Max: starterset.MaxPublished}
	}
	return changed, err
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidStarterSetStatusTransition
func (c *StarterSetHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedStarterSet, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStarterSet{}, ErrNotOperator
	}
	return c.changePublishing(ctx, id, revision, func(state boundary.StarterSetPublishingState) ([]domain.Event, error) {
		return starterset.DecideStarterSetRetire(state.Lifecycle, state.Publication, starterset.StarterSetRetireCommand{RetiredByOperatorID: operatorID}, c.now())
	})
}

// 公開・使用不可は公開の枠のタグも書くので、ほかのセットの公開・使用不可と衝突し、読み直して判断し直す（boundary.Change が繰り返す）。
// 比べる位置はこのセットのライフサイクルの状態だけ（理由は boundary.StarterSetPublishing）
func (c *StarterSetHandler) changePublishing(ctx context.Context, publicID uuid.UUID, revision int64, decide func(state boundary.StarterSetPublishingState) ([]domain.Event, error)) (ChangedStarterSet, error) {
	starterSetID, err := c.resolve(ctx, publicID)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.StarterSetPublishing(starterSetID), revision, decide)
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: publicID, Revision: next}, nil
}

// 準備中のものだけ消せる（公開したものは game に写して配っているため）。準備中でなければ ErrStarterSetNotDraft。
// 名前も手放す（後でほかのスターターセットが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）
func (c *StarterSetHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ErrNotOperator
	}
	starterSetID, err := c.resolve(ctx, id)
	if err != nil {
		return err
	}
	_, err = boundary.RetryOnConflict(ctx, func() (struct{}, error) {
		return struct{}{}, c.deleteOnce(ctx, starterSetID, revision, operatorID)
	})
	// 上限まで衝突し続けたのは、先に変えられたのと同じに扱う（boundary.Change と同じ）
	if errors.Is(err, domain.ErrConflict) {
		return ErrRevisionConflict
	}
	return starterSetError(err)
}

// 3 つの割り当て・ライフサイクルの状態・名簿の持ち主の 5 つの境界を 1 回で読み、どれかが画面の見た時点より後に変わっていれば断る
// （理由は NPCDeckHandler.deleteOnce と同じ）。公開の枠は読まない（消せるのは準備中だけで、公開の枠のタグを持つイベントを出さないため）
func (c *StarterSetHandler) deleteOnce(ctx context.Context, starterSetID starterset.ID, revision int64, operatorID operator.ID) error {
	loaded, err := c.store.Load(ctx,
		starterset.StarterSetGrantDecksSpecTag(starterSetID), starterset.StarterSetUnlockBoardsSpecTag(starterSetID),
		starterset.StarterSetUnlockNPCAvatarsSpecTag(starterSetID), starterset.StarterSetLifecycleTag(starterSetID),
		starterset.StarterSetNameOwnerTag(starterSetID),
	)
	if err != nil {
		return err
	}
	grantDecksState, err := starterset.EvolveStarterSetGrantDecks(starterset.StarterSetGrantDecksInitialState(starterSetID), loaded)
	if err != nil {
		return err
	}
	grantDecks, ok := grantDecksState.(starterset.StarterSetGrantDecks)
	if !ok {
		return starterset.ErrStarterSetNotFound
	}
	unlockBoardsState, err := starterset.EvolveStarterSetUnlockBoards(starterset.StarterSetUnlockBoardsInitialState(starterSetID), loaded)
	if err != nil {
		return err
	}
	unlockBoards, ok := unlockBoardsState.(starterset.StarterSetUnlockBoards)
	if !ok {
		return starterset.ErrStarterSetNotFound
	}
	unlockNPCAvatarsState, err := starterset.EvolveStarterSetUnlockNPCAvatars(starterset.StarterSetUnlockNPCAvatarsInitialState(starterSetID), loaded)
	if err != nil {
		return err
	}
	unlockNPCAvatars, ok := unlockNPCAvatarsState.(starterset.StarterSetUnlockNPCAvatars)
	if !ok {
		return starterset.ErrStarterSetNotFound
	}
	lifecycleState, err := starterset.EvolveStarterSetLifecycle(starterset.StarterSetLifecycleInitialState(starterSetID), loaded)
	if err != nil {
		return err
	}
	lifecycle, ok := lifecycleState.(starterset.StarterSetLifecycle)
	if !ok {
		return starterset.ErrStarterSetNotFound
	}
	nameState, err := starterset.EvolveStarterSetNameOwner(starterSetID, loaded)
	if err != nil {
		return err
	}
	if grantDecks.Position > revision || unlockBoards.Position > revision || unlockNPCAvatars.Position > revision ||
		lifecycle.Position > revision || nameState.Position > revision {
		return ErrRevisionConflict
	}
	events, err := starterset.DecideStarterSetDelete(grantDecks, unlockBoards, unlockNPCAvatars, lifecycle, nameState, starterset.StarterSetDeleteCommand{DeletedByOperatorID: operatorID}, c.now())
	if err != nil {
		return err
	}
	versions, err := domain.MergeVersions(grantDecks, unlockBoards, unlockNPCAvatars, lifecycle, nameState)
	if err != nil {
		return err
	}
	_, err = c.store.Save(ctx, domain.SaveCondition{Write: versions}, events)
	return err
}

func (c *StarterSetHandler) resolve(ctx context.Context, publicID uuid.UUID) (starterset.ID, error) {
	starterSetID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrStarterSetNotFound
	}
	return starterSetID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func starterSetError(err error) error {
	switch {
	case errors.Is(err, starterset.ErrStarterSetNotFound):
		return ErrStarterSetNotFound
	case errors.Is(err, starterset.ErrNameAlreadyRegistered):
		return ErrStarterSetNameAlreadyInUse
	case errors.Is(err, starterset.ErrNotDraft):
		return ErrStarterSetNotDraft
	case errors.Is(err, starterset.ErrInvalidStatusTransition):
		return ErrInvalidStarterSetStatusTransition
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newStarterSetName(field, value string) (starterset.Name, input.Error) {
	name, err := starterset.NewName(value)
	switch {
	case errors.Is(err, starterset.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, starterset.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: starterset.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}
