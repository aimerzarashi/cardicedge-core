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
	return &StarterSetHandler{
		store:      store,
		identifier: identifier,
		grantDecks: grantDecks,
		boards:     boards,
		npcAvatars: npcAvatars,
		now:        now,
	}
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
	// 衝突のやり直しを取引の外で囲む理由と、名前のタグで衝突したら ID を発行し直して判断し直す理由は CardHandler.register と同じ
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedStarterSet, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedStarterSet, error) {
			starterSetID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedStarterSet{}, err
			}
			saved, err := boundary.ExecuteOnce(
				ctx, c.store, starterset.StarterSetRegisterBoundary(starterSetID, name),
				func(state starterset.StarterSetRegisterState) ([]domain.Event, error) {
					return starterset.DecideStarterSetRegister(state, starterset.StarterSetRegisterCommand{
						StarterSetID:           starterSetID,
						PublicID:               publicID,
						Name:                   name,
						RegisteredByOperatorID: operatorID,
					}, c.now())
				},
			)
			if err != nil {
				return ChangedStarterSet{}, err
			}
			return ChangedStarterSet{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return registered, nil
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrStarterSetNotFound、その時点より後に、操作が書く境界で
// このスターターセットが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前・同じ割り当て等）は revision を進めない。
// 名前・割り当ては状態によらず変えられる（core#227 の決定 D。ライフサイクルの状態をほかの情報と依存させないため）

// 名前を変える。入力の誤りは input.Errors、ほかのスターターセットが使っている名前は ErrStarterSetNameAlreadyInUse。
// 書くのは名簿のタグだけなので、割り当て・状態の変更とは衝突しない
func (c *StarterSetHandler) Rename(
	ctx context.Context, id uuid.UUID, revision int64, nameValue string,
) (ChangedStarterSet, error) {
	name, invalid := newStarterSetName("name", nameValue)
	if invalid != nil {
		return ChangedStarterSet{}, input.Errors{invalid}
	}
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, starterset.StarterSetRenameBoundary(starterSetID, name), revision,
		func(state starterset.StarterSetRenameState) ([]domain.Event, error) {
			return starterset.DecideStarterSetRename(state, starterset.StarterSetRenameCommand{
				StarterSetID:        starterSetID,
				Name:                name,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 配るデッキの一覧を grantDeckIDs（配布デッキの公開 ID）に置き換える。一覧は 0 件でもよく（配るデッキが要るかは配布の流れが使うときに
// 確かめる。core#227 の決定 H）、件数の上限は持たない（NPCAvatarHandler.SetDecks と同じ）。入力の誤りはまとめて input.Errors で返す。
// 項目名は grantDeckIds.<番号>（同じデッキの 2 つ目以降は input.Duplicated、無い・削除した・配布デッキでないものは input.NotFound、
// 新しく割り当てるもので公開中でないものは input.Unavailable）。同じデッキの集まりなら（順番だけ違っても）変えずに成功する。
// 新しく割り当てるデッキのライフサイクルのタグを読むタグで読み、保存までに使用不可になれば衝突して読み直す（2026-12-14 オーナー。core#228）。
// 書くのは配るデッキのタグだけなので、ほかの割り当て・名前・状態の変更とは衝突しない
func (c *StarterSetHandler) SetGrantDecks(
	ctx context.Context, id uuid.UUID, revision int64, grantDeckIDs []uuid.UUID,
) (ChangedStarterSet, error) {
	ids, err := parseAssignments(ctx, "grantDeckIds", c.grantDecks, grantDeckIDs)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, starterset.StarterSetSetGrantDecksBoundary(starterSetID, ids), revision,
		func(state starterset.StarterSetSetGrantDecksState) ([]domain.Event, error) {
			return starterset.DecideStarterSetSetGrantDecks(state, starterset.StarterSetSetGrantDecksCommand{
				StarterSetID:        starterSetID,
				GrantDeckIDs:        ids,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[grantdeck.ID]](err); ok {
		return ChangedStarterSet{}, unavailableAssignments(
			"grantDeckIds", ids, unavailable.NotFoundIDs, unavailable.UnavailableIDs,
		)
	}
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 解放するボードの一覧を boardIDs（ボードの公開 ID）に置き換える。作りと誤りは SetGrantDecks と同じで、項目名は unlockBoardIds.<番号>
func (c *StarterSetHandler) SetUnlockBoards(
	ctx context.Context, id uuid.UUID, revision int64, boardIDs []uuid.UUID,
) (ChangedStarterSet, error) {
	ids, err := parseAssignments(ctx, "unlockBoardIds", c.boards, boardIDs)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, starterset.StarterSetSetUnlockBoardsBoundary(starterSetID, ids), revision,
		func(state starterset.StarterSetSetUnlockBoardsState) ([]domain.Event, error) {
			return starterset.DecideStarterSetSetUnlockBoards(state, starterset.StarterSetSetUnlockBoardsCommand{
				StarterSetID:        starterSetID,
				BoardIDs:            ids,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[board.ID]](err); ok {
		return ChangedStarterSet{}, unavailableAssignments(
			"unlockBoardIds", ids, unavailable.NotFoundIDs, unavailable.UnavailableIDs,
		)
	}
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 解放する NPC のアバターの一覧を npcAvatarIDs（NPC のアバターの公開 ID）に置き換える。作りと誤りは SetGrantDecks と同じで、
// 項目名は unlockNpcAvatarIds.<番号>
func (c *StarterSetHandler) SetUnlockNPCAvatars(
	ctx context.Context, id uuid.UUID, revision int64, npcAvatarIDs []uuid.UUID,
) (ChangedStarterSet, error) {
	ids, err := parseAssignments(ctx, "unlockNpcAvatarIds", c.npcAvatars, npcAvatarIDs)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, starterset.StarterSetSetUnlockNPCAvatarsBoundary(starterSetID, ids), revision,
		func(state starterset.StarterSetSetUnlockNPCAvatarsState) ([]domain.Event, error) {
			return starterset.DecideStarterSetSetUnlockNPCAvatars(
				state,
				starterset.StarterSetSetUnlockNPCAvatarsCommand{
					StarterSetID:        starterSetID,
					NPCAvatarIDs:        ids,
					ChangedByOperatorID: operatorID,
				},
				c.now(),
			)
		},
	)
	if unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[npcavatar.ID]](err); ok {
		return ChangedStarterSet{}, unavailableAssignments(
			"unlockNpcAvatarIds", ids, unavailable.NotFoundIDs, unavailable.UnavailableIDs,
		)
	}
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 公開中にする（使用不可からの公開し直しも）。公開に満たす中身の条件は無い（core#227 の決定 H）。公開中は同時に
// starterset.MaxPublished までで、ほかのセットが公開中なら ErrStarterSetLimitReached（上限の値は LimitReachedError）。
// 入れ替えは今のセットを使用不可にしてから（古いセットを自動で使用不可にすると、1 つの操作で 2 つのセットを変えるため）。
// すでに公開中なら変えずに成功する。公開の枠のタグも書くので、ほかのセットの公開・使用不可と衝突し、読み直して判断し直す。
// 比べる位置はこのセットのライフサイクルの状態だけ（ほかのセットの公開で画面の revision を古くしないため）
func (c *StarterSetHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedStarterSet, error) {
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, starterset.StarterSetPublishBoundary(starterSetID), revision,
		func(state starterset.StarterSetPublishState) ([]domain.Event, error) {
			return starterset.DecideStarterSetPublish(state, starterset.StarterSetPublishCommand{
				StarterSetID:          starterSetID,
				PublishedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if errors.Is(err, starterset.ErrLimitReached) {
		return ChangedStarterSet{}, &LimitReachedError{reason: ErrStarterSetLimitReached, Max: starterset.MaxPublished}
	}
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidStarterSetStatusTransition。
// 公開の枠のタグも書く理由と比べる位置は Publish と同じ
func (c *StarterSetHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedStarterSet, error) {
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, starterset.StarterSetRetireBoundary(starterSetID), revision,
		func(state starterset.StarterSetRetireState) ([]domain.Event, error) {
			return starterset.DecideStarterSetRetire(state, starterset.StarterSetRetireCommand{
				StarterSetID:        starterSetID,
				RetiredByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 準備中のものだけ消せる（公開したものは game に写して配っているため）。準備中でなければ ErrStarterSetNotDraft。
// 名前も手放す（後でほかのスターターセットが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）。
// 3 つの割り当て・ライフサイクル・名前のどれかが画面の見た時点より後に変わっていれば断る（削除はすべての面を終えるため）。
// 公開の枠は読まない（消せるのは準備中だけで、公開の枠のタグを持つイベントを出さないため）
func (c *StarterSetHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return err
	}
	_, executed := boundary.ExecuteSince(
		ctx, c.store, starterset.StarterSetDeleteBoundary(starterSetID), revision,
		func(state starterset.StarterSetDeleteState) ([]domain.Event, error) {
			return starterset.DecideStarterSetDelete(state, starterset.StarterSetDeleteCommand{
				StarterSetID:        starterSetID,
				DeletedByOperatorID: operatorID,
			}, c.now())
		},
	)
	return starterSetError(executed)
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが boundary.ExecuteSince を直接呼ぶ理由は CardHandler.prepare と同じ
func (c *StarterSetHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, starterset.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	starterSetID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, starterSetID, nil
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
