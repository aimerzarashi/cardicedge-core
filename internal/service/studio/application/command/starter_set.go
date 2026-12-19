package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type StarterSetHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[starterset.ID]
	// 割り当てるプリセットデッキ・ボード・NPC のアバターの公開 ID を引く。ほかの種類の ID は引けないので、種類の違いも「無い」になる
	presetDecks domain.Identifier[presetdeck.ID]
	boards      domain.Identifier[board.ID]
	npcAvatars  domain.Identifier[npcavatar.ID]
	now         func() time.Time
}

func NewStarterSetHandler(
	store domain.EventStore,
	identifier domain.Identifier[starterset.ID],
	presetDecks domain.Identifier[presetdeck.ID],
	boards domain.Identifier[board.ID],
	npcAvatars domain.Identifier[npcavatar.ID],
	now func() time.Time,
) *StarterSetHandler {
	return &StarterSetHandler{
		store:       store,
		identifier:  identifier,
		presetDecks: presetDecks,
		boards:      boards,
		npcAvatars:  npcAvatars,
		now:         now,
	}
}

// 操作の結果は、公開 ID と新しい revision だけにする（理由は ChangedNPCDeck と同じ）
type ChangedStarterSet struct {
	ID       uuid.UUID
	Revision int64
}

// 使用可・未公開のスターターセットを、解放するプリセットデッキ・解放するボード・解放する NPC のアバターが空のまま作る。操作した人は context のオペレーター。
// 入力の誤りは input.Errors、使われている名前（公開・使用可否によらず、すべてのスターターセットの中で）なら ErrStarterSetNameAlreadyInUse。
// revision は名前も持つ登録のイベントの位置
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
	registered, err := domain.RetryOnConflict(ctx, func() (ChangedStarterSet, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedStarterSet, error) {
			starterSetID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedStarterSet{}, err
			}
			command := starterset.RegisterCommand{
				StarterSetID:           starterSetID,
				PublicID:               publicID,
				Name:                   name,
				RegisteredByOperatorID: operatorID,
			}
			saved, err := domain.ExecuteOnce(ctx, c.store, command, c.now())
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

// 変える・消す操作は、どれも revision が画面で見た時点。登録していなければ ErrStarterSetNotFound、削除したなら ErrStarterSetDeleted、
// その時点より後に、操作が読むタグでこのスターターセットが変わっていれば ErrRevisionConflict。
// 変わらない操作（同じ名前・同じ割り当て等）は revision を進めない。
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
	command := starterset.RenameCommand{
		StarterSetID:        starterSetID,
		Name:                name,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 解放するプリセットデッキの一覧を presetDeckIDs（プリセットデッキの公開 ID）に置き換える。一覧は 0 件でもよく
// （要るかは配布の流れが使うときに確かめる。core#227 の決定 H）、件数の上限は持たない（NPCAvatarHandler.SetDecks と同じ）。
// 入力の誤りはまとめて input.Errors で返す。項目名は unlockPresetDeckIds.<番号>（同じデッキの 2 つ目以降は input.Duplicated、
// 無い・削除した・プリセットデッキでないものは input.NotFound、新しく割り当てるもので使用不可のものは input.Unavailable）。同じデッキの集まりなら（順番だけ違っても）変えずに成功する。
// 新しく割り当てるデッキのライフサイクルのタグを読むタグで読み、保存までに使用不可になれば衝突して読み直す（core#231）。
// 書くのは解放するプリセットデッキのタグだけなので、ほかの割り当て・名前・状態の変更とは衝突しない
func (c *StarterSetHandler) SetUnlockPresetDecks(
	ctx context.Context, id uuid.UUID, revision int64, presetDeckIDs []uuid.UUID,
) (ChangedStarterSet, error) {
	ids, err := parseAssignments(ctx, "unlockPresetDeckIds", c.presetDecks, presetDeckIDs)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	command := starterset.SetUnlockPresetDecksCommand{
		StarterSetID:        starterSetID,
		PresetDeckIDs:       ids,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if unavailable, ok := errors.AsType[*starterset.AssignmentUnavailableError[presetdeck.ID]](err); ok {
		return ChangedStarterSet{}, unavailableAssignments(
			"unlockPresetDeckIds", ids, unavailable.NotFoundIDs, unavailable.UnavailableIDs,
		)
	}
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 解放するボードの一覧を boardIDs（ボードの公開 ID）に置き換える。作りと誤りは SetUnlockPresetDecks と同じで、項目名は unlockBoardIds.<番号>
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
	command := starterset.SetUnlockBoardsCommand{
		StarterSetID:        starterSetID,
		BoardIDs:            ids,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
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

// 解放する NPC のアバターの一覧を npcAvatarIDs（NPC のアバターの公開 ID）に置き換える。作りと誤りは SetUnlockPresetDecks と同じで、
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
	command := starterset.SetUnlockNPCAvatarsCommand{
		StarterSetID:        starterSetID,
		NPCAvatarIDs:        ids,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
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

// 公開する（今の姿の Snapshot を出す）。使用可なら、満たしていない条件のすべてを *NotPublishableError で返す。
// 公開する中身が画面の見た時点より後に変わっていれば断る
func (c *StarterSetHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedStarterSet, error) {
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	// 先に読む理由は PresetDeckHandler.Publish と同じ
	loaded, err := c.store.Load(
		ctx,
		starterset.UnlockPresetDecksSpecTag(starterSetID),
		starterset.UnlockBoardsSpecTag(starterSetID),
		starterset.UnlockNPCAvatarsSpecTag(starterSetID),
	)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	presetDeckIDs, err := starterset.EvolveUnlockPresetDecks(starterSetID, loaded)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	boardIDs, err := starterset.EvolveUnlockBoards(starterSetID, loaded)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	npcAvatarIDs, err := starterset.EvolveUnlockNPCAvatars(starterSetID, loaded)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	command := starterset.PublishCommand{
		StarterSetID:          starterSetID,
		PresetDeckIDs:         presetDeckIDs,
		BoardIDs:              boardIDs,
		NPCAvatarIDs:          npcAvatarIDs,
		PublishedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if refused, ok := errors.AsType[*starterset.NotPublishableError](err); ok {
		return ChangedStarterSet{}, c.notPublishable(ctx, refused.Problems)
	}
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 使用可否を変える。同じ値なら変えずに成功する。参照しているマスタがあっても断らない（参照する側が、公開するときに確かめるため。core#231）
func (c *StarterSetHandler) ChangeAvailability(
	ctx context.Context, id uuid.UUID, revision int64, availabilityValue string,
) (ChangedStarterSet, error) {
	availability, err := master.NewAvailability(availabilityValue)
	if err != nil {
		return ChangedStarterSet{}, input.Errors{&input.InvalidFormat{Field: "availability"}}
	}
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStarterSet{}, err
	}
	command := starterset.ChangeAvailabilityCommand{
		StarterSetID:        starterSetID,
		Availability:        availability,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedStarterSet{}, starterSetError(err)
	}
	return ChangedStarterSet{ID: id, Revision: next}, nil
}

// 公開したことが無いものだけ消せる（公開したものは game に写して配っているため）。公開したことがあれば ErrStarterSetAlreadyPublished。
// 名前も手放す（後でほかのスターターセットが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）。
// 3 つの割り当て・ライフサイクル・名前のどれかが画面の見た時点より後に変わっていれば断る（削除はすべての面を終えるため）。
func (c *StarterSetHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, starterSetID, err := c.prepare(ctx, id)
	if err != nil {
		return err
	}
	command := starterset.DeleteCommand{
		StarterSetID:        starterSetID,
		DeletedByOperatorID: operatorID,
	}
	_, executed := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	return starterSetError(executed)
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが domain.ExecuteSince を直接呼ぶ理由は CardHandler.prepare と同じ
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
	case errors.Is(err, starterset.ErrStarterSetDeleted):
		return ErrStarterSetDeleted
	case errors.Is(err, starterset.ErrNameAlreadyRegistered):
		return ErrStarterSetNameAlreadyInUse
	case errors.Is(err, starterset.ErrAlreadyPublished):
		return ErrStarterSetAlreadyPublished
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

func (c *StarterSetHandler) notPublishable(ctx context.Context, refused []starterset.PublishProblem) error {
	problems := make([]PublishProblem, 0, len(refused))
	for _, problem := range refused {
		switch found := problem.(type) {
		case starterset.PresetDeckMissing:
			problems = append(problems, AssignmentMissing{Kind: MasterKindPresetDeck})
		case starterset.PresetDecksUnavailable:
			references, err := presetDeckReferences(ctx, c.store, c.presetDecks, found.PresetDeckIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnavailable{References: references})
		case starterset.PresetDecksUnpublished:
			references, err := presetDeckReferences(ctx, c.store, c.presetDecks, found.PresetDeckIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnpublished{References: references})
		case starterset.BoardsUnavailable:
			references, err := boardReferences(ctx, c.store, c.boards, found.BoardIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnavailable{References: references})
		case starterset.BoardsUnpublished:
			references, err := boardReferences(ctx, c.store, c.boards, found.BoardIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnpublished{References: references})
		case starterset.NPCAvatarsUnavailable:
			references, err := npcAvatarReferences(ctx, c.store, c.npcAvatars, found.NPCAvatarIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnavailable{References: references})
		case starterset.NPCAvatarsUnpublished:
			references, err := npcAvatarReferences(ctx, c.store, c.npcAvatars, found.NPCAvatarIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnpublished{References: references})
		default:
			return fmt.Errorf("command: unknown publish problem: %T", problem)
		}
	}
	return &NotPublishableError{Problems: problems}
}
