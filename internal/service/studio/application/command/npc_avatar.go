package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type NPCAvatarHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[npcavatar.ID]
	// 割り当てる NPC のデッキ・思考パターンの公開 ID を引く。ほかの種類の ID は引けないので、種類の違いも「無い」になる
	npcDecks    domain.Identifier[npcdeck.ID]
	npcMindsets domain.Identifier[npcmindset.ID]
	now         func() time.Time
}

func NewNPCAvatarHandler(
	store domain.EventStore,
	identifier domain.Identifier[npcavatar.ID],
	npcDecks domain.Identifier[npcdeck.ID],
	npcMindsets domain.Identifier[npcmindset.ID],
	now func() time.Time,
) *NPCAvatarHandler {
	return &NPCAvatarHandler{store: store, identifier: identifier, npcDecks: npcDecks, npcMindsets: npcMindsets, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（理由は ChangedNPCDeck と同じ）
type ChangedNPCAvatar struct {
	ID       uuid.UUID
	Revision int64
}

// 準備中の NPC のアバターを、使うデッキ・思考パターンが空のまま作る。操作した人は context のオペレーター。
// 入力の誤りは input.Errors、使われている名前（状態によらず、すべての NPC のアバターの中で）なら ErrNPCAvatarNameAlreadyInUse。
// revision は保存した最後のイベント（名前の登録）の位置（理由は NPCDeckHandler.Register と同じ）
func (c *NPCAvatarHandler) Register(ctx context.Context, nameValue string) (ChangedNPCAvatar, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCAvatar{}, ErrNotOperator
	}
	name, invalid := newNPCAvatarName("name", nameValue)
	if invalid != nil {
		return ChangedNPCAvatar{}, input.Errors{invalid}
	}
	// 名前のタグで衝突したら読み直して判断し直す（理由は CardHandler.register と同じ）
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedNPCAvatar, error) {
		return c.registerOnce(ctx, operatorID, name)
	})
	if errors.Is(err, npcavatar.ErrNameAlreadyRegistered) {
		return ChangedNPCAvatar{}, ErrNPCAvatarNameAlreadyInUse
	}
	return registered, err
}

func (c *NPCAvatarHandler) registerOnce(ctx context.Context, operatorID operator.ID, name npcavatar.Name) (ChangedNPCAvatar, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ。持ち主のタグは読まない（これから発行する ID なので、イベントは無い）
	loaded, err := c.store.Load(ctx, npcavatar.NPCAvatarNameTag(name))
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	now := c.now()
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedNPCAvatar, error) {
		npcAvatarID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return ChangedNPCAvatar{}, err
		}
		nameState, err := npcavatar.EvolveNPCAvatarName(npcAvatarID, name, loaded)
		if err != nil {
			return ChangedNPCAvatar{}, err
		}
		avatarState := npcavatar.NPCAvatarInitialState(npcAvatarID)
		registered, err := npcavatar.DecideNPCAvatarRegister(avatarState, npcavatar.NPCAvatarRegisterCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
		if err != nil {
			return ChangedNPCAvatar{}, err
		}
		nameRegistered, err := npcavatar.DecideNPCAvatarNameRegister(nameState, npcavatar.NPCAvatarNameRegisterCommand{NPCAvatarID: npcAvatarID, Name: name}, now)
		if err != nil {
			return ChangedNPCAvatar{}, err
		}
		versions, err := domain.MergeVersions(avatarState, nameState)
		if err != nil {
			return ChangedNPCAvatar{}, err
		}
		saved, err := c.store.Save(ctx, domain.SaveCondition{Write: versions}, append(registered, nameRegistered...))
		if err != nil {
			return ChangedNPCAvatar{}, err
		}
		return ChangedNPCAvatar{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
	})
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrNPCAvatarNotFound、その時点より後に、操作が読む境界で
// この NPC のアバターが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前・同じ割り当て等）は revision を進めない。
// 名前・割り当ては状態によらず変えられる（core#226。ライフサイクルの状態をほかの情報と依存させないため）

// 名前を変える。入力の誤りは input.Errors、ほかの NPC のアバターが使っている名前は ErrNPCAvatarNameAlreadyInUse。
// 書くのは名簿のタグだけなので、割り当て・状態の変更とは衝突しない
func (c *NPCAvatarHandler) Rename(ctx context.Context, id uuid.UUID, revision int64, nameValue string) (ChangedNPCAvatar, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCAvatar{}, ErrNotOperator
	}
	name, invalid := newNPCAvatarName("name", nameValue)
	if invalid != nil {
		return ChangedNPCAvatar{}, input.Errors{invalid}
	}
	npcAvatarID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCAvatarName(npcAvatarID, name), revision, func(state npcavatar.NPCAvatarNameState) ([]domain.Event, error) {
		return npcavatar.DecideNPCAvatarNameChange(state, npcavatar.NPCAvatarNameChangeCommand{NPCAvatarID: npcAvatarID, Name: name, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 使うデッキの一覧を deckIDs（NPC のデッキの公開 ID）に置き換える。一覧は 0 件でもよく、件数の上限は持たない
// （決まりから導ける値が無く、新しい決まりをここで作らないため）。入力の誤りはまとめて input.Errors で返す。項目名は deckIds.<番号>
// （同じデッキの 2 つ目以降は input.Duplicated、無い・削除した・NPC のデッキでないものは input.NotFound、新しく割り当てるもので
// 公開中でないものは input.Unavailable）。同じデッキの集まりなら（順番だけ違っても）変えずに成功する。
// 書くのは使うデッキのタグだけなので、思考パターン・名前・状態の変更とは衝突しない
func (c *NPCAvatarHandler) SetDecks(ctx context.Context, id uuid.UUID, revision int64, deckIDs []uuid.UUID) (ChangedNPCAvatar, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCAvatar{}, ErrNotOperator
	}
	npcDeckIDs, err := parseAssignments(ctx, "deckIds", c.npcDecks, deckIDs)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	npcAvatarID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCAvatarDecks(npcAvatarID), revision, func(state npcavatar.NPCAvatarDecks) ([]domain.Event, error) {
		if err := requirePublished(ctx, "deckIds", state.NPCDeckIDs, npcDeckIDs, c.npcDeckAvailability); err != nil {
			return nil, err
		}
		return npcavatar.DecideNPCAvatarSetDecks(state, npcavatar.NPCAvatarSetDecksCommand{NPCDeckIDs: npcDeckIDs, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 使う思考パターンの一覧を mindsetIDs（NPC の思考パターンの公開 ID）に置き換える。作りと誤りは SetDecks と同じで、項目名は mindsetIds.<番号>。
// 書くのは使う思考パターンのタグだけなので、デッキ・名前・状態の変更とは衝突しない
func (c *NPCAvatarHandler) SetMindsets(ctx context.Context, id uuid.UUID, revision int64, mindsetIDs []uuid.UUID) (ChangedNPCAvatar, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCAvatar{}, ErrNotOperator
	}
	npcMindsetIDs, err := parseAssignments(ctx, "mindsetIds", c.npcMindsets, mindsetIDs)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	npcAvatarID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCAvatarMindsets(npcAvatarID), revision, func(state npcavatar.NPCAvatarMindsets) ([]domain.Event, error) {
		if err := requirePublished(ctx, "mindsetIds", state.NPCMindsetIDs, npcMindsetIDs, c.npcMindsetAvailability); err != nil {
			return nil, err
		}
		return npcavatar.DecideNPCAvatarSetMindsets(state, npcavatar.NPCAvatarSetMindsetsCommand{NPCMindsetIDs: npcMindsetIDs, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 公開 ID を内部 ID にする。誤りは最初の 1 つで止めず、まとめて返す（parseCardCounts と同じ）。
// 削除したものも識別子は残るので、ここでは引ける（削除したかは requirePublished でライフサイクルを読んで見分ける）
func parseAssignments[I domain.ID](ctx context.Context, field string, identifier domain.Identifier[I], publicIDs []uuid.UUID) ([]I, error) {
	resolved, err := identifier.ResolveAll(ctx, publicIDs)
	if err != nil {
		return nil, err
	}
	invalid := input.Errors{}
	ids := make([]I, 0, len(publicIDs))
	seen := make(map[uuid.UUID]bool, len(publicIDs))
	for i, publicID := range publicIDs {
		itemField := fmt.Sprintf("%s.%d", field, i)
		if seen[publicID] {
			invalid = append(invalid, &input.Duplicated{Field: itemField})
			continue
		}
		seen[publicID] = true
		id, found := resolved[publicID]
		if !found {
			invalid = append(invalid, &input.NotFound{Field: itemField})
			continue
		}
		ids = append(ids, id)
	}
	if len(invalid) > 0 {
		return nil, invalid
	}
	return ids, nil
}

// 割り当てる相手の今のライフサイクル。削除した・登録されていないものは exists が false
type availability struct {
	exists    bool
	published bool
}

// 新しく割り当てるもの（今の一覧に無いもの）が公開中か確かめる。位置は requested の並び（入力の番号）と同じ。
// 今ある（その後に使用不可にした）ものは確かめない（外さずに、ほかのものだけを変えられるように）。
// 相手のライフサイクルのタグは読むだけで、保存の衝突の条件には入れない（core#226 の決定 G。入れると、相手の公開・使用不可と
// アバターの割り当てが互いに止め合うため）。読んでから保存するまでの間に使用不可にされる競合は許す（使えるかは選ぶときにも確かめる）
func requirePublished[I domain.ID](ctx context.Context, field string, current, requested []I, availabilityOf func(context.Context, I) (availability, error)) error {
	invalid := input.Errors{}
	for i, id := range requested {
		if slices.Contains(current, id) {
			continue
		}
		state, err := availabilityOf(ctx, id)
		if err != nil {
			return err
		}
		itemField := fmt.Sprintf("%s.%d", field, i)
		switch {
		case !state.exists:
			invalid = append(invalid, &input.NotFound{Field: itemField})
		case !state.published:
			invalid = append(invalid, &input.Unavailable{Field: itemField})
		}
	}
	if len(invalid) > 0 {
		return invalid
	}
	return nil
}

// 1 つずつ読むのは、ライフサイクルの Evolve がタグの種類だけで絞り、ID では絞らないため（まとめて読むと、ほかのデッキのイベントが混ざる）
func (c *NPCAvatarHandler) npcDeckAvailability(ctx context.Context, npcDeckID npcdeck.ID) (availability, error) {
	loaded, err := c.store.Load(ctx, npcdeck.NPCDeckLifecycleTag(npcDeckID))
	if err != nil {
		return availability{}, err
	}
	state, err := npcdeck.EvolveNPCDeckLifecycle(npcdeck.NPCDeckLifecycleInitialState(npcDeckID), loaded)
	if err != nil {
		return availability{}, err
	}
	lifecycle, ok := state.(npcdeck.NPCDeckLifecycle)
	if !ok {
		return availability{}, nil
	}
	return availability{exists: true, published: lifecycle.Status == npcdeck.StatusPublished}, nil
}

// 1 つずつ読む理由は npcDeckAvailability と同じ
func (c *NPCAvatarHandler) npcMindsetAvailability(ctx context.Context, npcMindsetID npcmindset.ID) (availability, error) {
	loaded, err := c.store.Load(ctx, npcmindset.NPCMindsetLifecycleTag(npcMindsetID))
	if err != nil {
		return availability{}, err
	}
	state, err := npcmindset.EvolveNPCMindsetLifecycle(npcmindset.NPCMindsetLifecycleInitialState(npcMindsetID), loaded)
	if err != nil {
		return availability{}, err
	}
	lifecycle, ok := state.(npcmindset.NPCMindsetLifecycle)
	if !ok {
		return availability{}, nil
	}
	return availability{exists: true, published: lifecycle.Status == npcmindset.StatusPublished}, nil
}

// 公開中にする（使用不可からの公開し直しも）。公開に満たす条件は無い（core#226 の決定 H。使うデッキが使えるかは選ぶときに確かめる）。
// すでに公開中なら変えずに成功する
func (c *NPCAvatarHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCAvatar, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCAvatar{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(state npcavatar.NPCAvatarLifecycle) ([]domain.Event, error) {
		return npcavatar.DecideNPCAvatarPublish(state, npcavatar.NPCAvatarPublishCommand{PublishedByOperatorID: operatorID}, c.now())
	})
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidNPCAvatarStatusTransition
func (c *NPCAvatarHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCAvatar, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCAvatar{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(state npcavatar.NPCAvatarLifecycle) ([]domain.Event, error) {
		return npcavatar.DecideNPCAvatarRetire(state, npcavatar.NPCAvatarRetireCommand{RetiredByOperatorID: operatorID}, c.now())
	})
}

// 準備中のものだけ消せる（公開したものはスターターセット等から使われうるため）。準備中でなければ ErrNPCAvatarNotDraft。
// 名前も手放す（後でほかの NPC のアバターが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）
func (c *NPCAvatarHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ErrNotOperator
	}
	npcAvatarID, err := c.resolve(ctx, id)
	if err != nil {
		return err
	}
	_, err = boundary.RetryOnConflict(ctx, func() (struct{}, error) {
		return struct{}{}, c.deleteOnce(ctx, npcAvatarID, revision, operatorID)
	})
	// 上限まで衝突し続けたのは、先に変えられたのと同じに扱う（boundary.Change と同じ）
	if errors.Is(err, domain.ErrConflict) {
		return ErrRevisionConflict
	}
	return npcAvatarError(err)
}

// 使うデッキ・使う思考パターン・ライフサイクルの状態・名簿の持ち主の 4 つの境界を 1 回で読み、どれかが画面の見た時点より後に
// 変わっていれば断る（理由は NPCDeckHandler.deleteOnce と同じ）
func (c *NPCAvatarHandler) deleteOnce(ctx context.Context, npcAvatarID npcavatar.ID, revision int64, operatorID operator.ID) error {
	loaded, err := c.store.Load(ctx,
		npcavatar.NPCAvatarDecksSpecTag(npcAvatarID), npcavatar.NPCAvatarMindsetsSpecTag(npcAvatarID),
		npcavatar.NPCAvatarLifecycleTag(npcAvatarID), npcavatar.NPCAvatarNameOwnerTag(npcAvatarID),
	)
	if err != nil {
		return err
	}
	decksState, err := npcavatar.EvolveNPCAvatarDecks(npcavatar.NPCAvatarDecksInitialState(npcAvatarID), loaded)
	if err != nil {
		return err
	}
	decks, ok := decksState.(npcavatar.NPCAvatarDecks)
	if !ok {
		return npcavatar.ErrNPCAvatarNotFound
	}
	mindsetsState, err := npcavatar.EvolveNPCAvatarMindsets(npcavatar.NPCAvatarMindsetsInitialState(npcAvatarID), loaded)
	if err != nil {
		return err
	}
	mindsets, ok := mindsetsState.(npcavatar.NPCAvatarMindsets)
	if !ok {
		return npcavatar.ErrNPCAvatarNotFound
	}
	lifecycleState, err := npcavatar.EvolveNPCAvatarLifecycle(npcavatar.NPCAvatarLifecycleInitialState(npcAvatarID), loaded)
	if err != nil {
		return err
	}
	lifecycle, ok := lifecycleState.(npcavatar.NPCAvatarLifecycle)
	if !ok {
		return npcavatar.ErrNPCAvatarNotFound
	}
	nameState, err := npcavatar.EvolveNPCAvatarNameOwner(npcAvatarID, loaded)
	if err != nil {
		return err
	}
	if decks.Position > revision || mindsets.Position > revision || lifecycle.Position > revision || nameState.Position > revision {
		return ErrRevisionConflict
	}
	events, err := npcavatar.DecideNPCAvatarDelete(decks, mindsets, lifecycle, nameState, npcavatar.NPCAvatarDeleteCommand{DeletedByOperatorID: operatorID}, c.now())
	if err != nil {
		return err
	}
	versions, err := domain.MergeVersions(decks, mindsets, lifecycle, nameState)
	if err != nil {
		return err
	}
	_, err = c.store.Save(ctx, domain.SaveCondition{Write: versions}, events)
	return err
}

func (c *NPCAvatarHandler) changeLifecycle(ctx context.Context, publicID uuid.UUID, revision int64, decide func(state npcavatar.NPCAvatarLifecycle) ([]domain.Event, error)) (ChangedNPCAvatar, error) {
	npcAvatarID, err := c.resolve(ctx, publicID)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCAvatarLifecycle(npcAvatarID), revision, decide)
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: publicID, Revision: next}, nil
}

func (c *NPCAvatarHandler) resolve(ctx context.Context, publicID uuid.UUID) (npcavatar.ID, error) {
	npcAvatarID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrNPCAvatarNotFound
	}
	return npcAvatarID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func npcAvatarError(err error) error {
	switch {
	case errors.Is(err, npcavatar.ErrNPCAvatarNotFound):
		return ErrNPCAvatarNotFound
	case errors.Is(err, npcavatar.ErrNameAlreadyRegistered):
		return ErrNPCAvatarNameAlreadyInUse
	case errors.Is(err, npcavatar.ErrNotDraft):
		return ErrNPCAvatarNotDraft
	case errors.Is(err, npcavatar.ErrInvalidStatusTransition):
		return ErrInvalidNPCAvatarStatusTransition
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newNPCAvatarName(field, value string) (npcavatar.Name, input.Error) {
	name, err := npcavatar.NewName(value)
	switch {
	case errors.Is(err, npcavatar.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, npcavatar.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: npcavatar.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}
