package command

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type NPCDeckHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[npcdeck.ID]
	// 入れるカードの公開 ID を内部 ID に引く
	cards    domain.Identifier[card.ID]
	getRules GetGameRuleFunc
	now      func() time.Time
}

func NewNPCDeckHandler(store domain.EventStore, identifier domain.Identifier[npcdeck.ID], cards domain.Identifier[card.ID], getRules GetGameRuleFunc, now func() time.Time) *NPCDeckHandler {
	return &NPCDeckHandler{store: store, identifier: identifier, cards: cards, getRules: getRules, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（内容は返さない。画面は詳細を読み直し、その revision を持つ）
type ChangedNPCDeck struct {
	ID       uuid.UUID
	Revision int64
}

// 空のNPC のデッキ（準備中）を作る。操作した人は context のオペレーター。入力の誤りは input.Errors、
// 使われている名前（状態によらず、すべてのNPC のデッキの中で）なら ErrNPCDeckNameAlreadyInUse。
// revision は保存した最後のイベント（名前の登録）の位置（画面はここまで投影が進むのを待つ。名前の無い行を読まないため）
func (c *NPCDeckHandler) Register(ctx context.Context, nameValue string) (ChangedNPCDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCDeck{}, ErrNotOperator
	}
	name, invalid := newNPCDeckName("name", nameValue)
	if invalid != nil {
		return ChangedNPCDeck{}, input.Errors{invalid}
	}
	// 名前のタグで衝突したら読み直して判断し直す（理由は CardHandler.register と同じ）
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedNPCDeck, error) {
		return c.registerOnce(ctx, operatorID, name)
	})
	if errors.Is(err, npcdeck.ErrNameAlreadyRegistered) {
		return ChangedNPCDeck{}, ErrNPCDeckNameAlreadyInUse
	}
	return registered, err
}

func (c *NPCDeckHandler) registerOnce(ctx context.Context, operatorID operator.ID, name npcdeck.Name) (ChangedNPCDeck, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ。持ち主のタグは読まない（これから発行する ID なので、イベントは無い）
	loaded, err := c.store.Load(ctx, npcdeck.NPCDeckNameTag(name))
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	now := c.now()
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedNPCDeck, error) {
		npcDeckID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return ChangedNPCDeck{}, err
		}
		nameState, err := npcdeck.EvolveNPCDeckName(npcDeckID, name, loaded)
		if err != nil {
			return ChangedNPCDeck{}, err
		}
		deckState := npcdeck.NPCDeckInitialState(npcDeckID)
		registered, err := npcdeck.DecideNPCDeckRegister(deckState, npcdeck.NPCDeckRegisterCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
		if err != nil {
			return ChangedNPCDeck{}, err
		}
		nameRegistered, err := npcdeck.DecideNPCDeckNameRegister(nameState, npcdeck.NPCDeckNameRegisterCommand{NPCDeckID: npcDeckID, Name: name}, now)
		if err != nil {
			return ChangedNPCDeck{}, err
		}
		versions, err := domain.MergeVersions(deckState, nameState)
		if err != nil {
			return ChangedNPCDeck{}, err
		}
		saved, err := c.store.Save(ctx, domain.SaveCondition{Write: versions}, append(registered, nameRegistered...))
		if err != nil {
			return ChangedNPCDeck{}, err
		}
		return ChangedNPCDeck{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
	})
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrNPCDeckNotFound、その時点より後に、操作が読む境界で
// このNPC のデッキが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前等）は revision を進めない。
// 名前・枚数は状態によらず変えられる（core#223。studio の編集と状態の仕様を見直すまで、いったん制限を外す）

// 名前を変える。入力の誤りは input.Errors、ほかのNPC のデッキが使っている名前は ErrNPCDeckNameAlreadyInUse。
// 書くのは名簿のタグだけなので、枚数・状態の変更とは衝突しない
func (c *NPCDeckHandler) Rename(ctx context.Context, id uuid.UUID, revision int64, nameValue string) (ChangedNPCDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCDeck{}, ErrNotOperator
	}
	name, invalid := newNPCDeckName("name", nameValue)
	if invalid != nil {
		return ChangedNPCDeck{}, input.Errors{invalid}
	}
	npcDeckID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCDeckName(npcDeckID, name), revision, func(state npcdeck.NPCDeckNameState) ([]domain.Event, error) {
		return npcdeck.DecideNPCDeckNameChange(state, npcdeck.NPCDeckNameChangeCommand{NPCDeckID: npcDeckID, Name: name, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedNPCDeck{}, npcDeckError(err)
	}
	return ChangedNPCDeck{ID: id, Revision: next}, nil
}

// 入力の誤り（cards.N.cardId の重複・無いカード、cards.N.count の範囲、一覧が長すぎる、変えた後の合計が決まりの枚数を超える）は
// input.Errors。ライフサイクルの状態によらず変えられ、入れるカードの状態も見ない（core#223）
func (c *NPCDeckHandler) SetCardCounts(ctx context.Context, id uuid.UUID, revision int64, cards []CardCountInput) (ChangedNPCDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCDeck{}, ErrNotOperator
	}
	rules, err := c.getRules(ctx)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	requested, err := parseCardCounts(ctx, c.cards, rules, cards)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	npcDeckID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCDeckSpec(npcDeckID), revision, func(deck npcdeck.NPCDeck) ([]domain.Event, error) {
		return npcdeck.DecideNPCDeckSetCardCounts(deck, npcdeck.NPCDeckSetCardCountsCommand{
			Set: requested.set, Remove: requested.remove, MatchSpec: rules, ChangedByOperatorID: operatorID,
		}, c.now())
	})
	if errors.Is(err, npcdeck.ErrTotalCountTooLarge) {
		return ChangedNPCDeck{}, input.Errors{&input.TotalTooLarge{Field: "cards", Max: rules.TotalCardCount.Int()}}
	}
	if err != nil {
		return ChangedNPCDeck{}, npcDeckError(err)
	}
	return ChangedNPCDeck{ID: id, Revision: next}, nil
}

// 公開中にする（使用不可からの公開し直しも）。カードの構成は見ない（合計・入っているカードが使えるかは、NPC のアバターに割り当てるとき等に
// 確かめる。core#223）。公開中の数に上限は持たない。すでに公開中なら変えずに成功する
func (c *NPCDeckHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCDeck{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(deck npcdeck.NPCDeckLifecycle) ([]domain.Event, error) {
		return npcdeck.DecideNPCDeckPublish(deck, npcdeck.NPCDeckPublishCommand{PublishedByOperatorID: operatorID}, c.now())
	})
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidNPCDeckStatusTransition
func (c *NPCDeckHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCDeck{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(deck npcdeck.NPCDeckLifecycle) ([]domain.Event, error) {
		return npcdeck.DecideNPCDeckRetire(deck, npcdeck.NPCDeckRetireCommand{RetiredByOperatorID: operatorID}, c.now())
	})
}

// 準備中のものだけ消せる（公開したものは NPC のアバターから使われうるため）。準備中でなければ ErrNPCDeckNotDraft。
// 名前も手放す（後でほかのNPC のデッキが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）
func (c *NPCDeckHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ErrNotOperator
	}
	npcDeckID, err := c.resolve(ctx, id)
	if err != nil {
		return err
	}
	_, err = boundary.RetryOnConflict(ctx, func() (struct{}, error) {
		return struct{}{}, c.deleteOnce(ctx, npcDeckID, revision, operatorID)
	})
	// 上限まで衝突し続けたのは、先に変えられたのと同じに扱う（boundary.Change と同じ）
	if errors.Is(err, domain.ErrConflict) {
		return ErrRevisionConflict
	}
	return npcDeckError(err)
}

// 性能・ライフサイクルの状態・名簿の持ち主の 3 つの境界を 1 回で読み、どれかが画面の見た時点より後に変わっていれば断る
// （削除はすべての面を終えるため。境界を複数使う操作は、数が少ないうちは boundary.Change に載せずそれぞれで書く。core#223 の決定 H）
func (c *NPCDeckHandler) deleteOnce(ctx context.Context, npcDeckID npcdeck.ID, revision int64, operatorID operator.ID) error {
	loaded, err := c.store.Load(ctx,
		npcdeck.NPCDeckSpecTag(npcDeckID), npcdeck.NPCDeckLifecycleTag(npcDeckID), npcdeck.NPCDeckNameOwnerTag(npcDeckID),
	)
	if err != nil {
		return err
	}
	specState, err := npcdeck.EvolveNPCDeck(npcdeck.NPCDeckSpecInitialState(npcDeckID), loaded)
	if err != nil {
		return err
	}
	deck, ok := specState.(npcdeck.NPCDeck)
	if !ok {
		return npcdeck.ErrNPCDeckNotFound
	}
	lifecycleState, err := npcdeck.EvolveNPCDeckLifecycle(npcdeck.NPCDeckLifecycleInitialState(npcDeckID), loaded)
	if err != nil {
		return err
	}
	lifecycle, ok := lifecycleState.(npcdeck.NPCDeckLifecycle)
	if !ok {
		return npcdeck.ErrNPCDeckNotFound
	}
	nameState, err := npcdeck.EvolveNPCDeckNameOwner(npcDeckID, loaded)
	if err != nil {
		return err
	}
	if deck.Position > revision || lifecycle.Position > revision || nameState.Position > revision {
		return ErrRevisionConflict
	}
	events, err := npcdeck.DecideNPCDeckDelete(deck, lifecycle, nameState, npcdeck.NPCDeckDeleteCommand{DeletedByOperatorID: operatorID}, c.now())
	if err != nil {
		return err
	}
	versions, err := domain.MergeVersions(deck, lifecycle, nameState)
	if err != nil {
		return err
	}
	_, err = c.store.Save(ctx, domain.SaveCondition{Write: versions}, events)
	return err
}

func (c *NPCDeckHandler) changeLifecycle(ctx context.Context, publicID uuid.UUID, revision int64, decide func(deck npcdeck.NPCDeckLifecycle) ([]domain.Event, error)) (ChangedNPCDeck, error) {
	npcDeckID, err := c.resolve(ctx, publicID)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCDeckLifecycle(npcDeckID), revision, decide)
	if err != nil {
		return ChangedNPCDeck{}, npcDeckError(err)
	}
	return ChangedNPCDeck{ID: publicID, Revision: next}, nil
}

func (c *NPCDeckHandler) resolve(ctx context.Context, publicID uuid.UUID) (npcdeck.ID, error) {
	npcDeckID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrNPCDeckNotFound
	}
	return npcDeckID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func npcDeckError(err error) error {
	switch {
	case errors.Is(err, npcdeck.ErrNPCDeckNotFound):
		return ErrNPCDeckNotFound
	case errors.Is(err, npcdeck.ErrNameAlreadyRegistered):
		return ErrNPCDeckNameAlreadyInUse
	case errors.Is(err, npcdeck.ErrNotDraft):
		return ErrNPCDeckNotDraft
	case errors.Is(err, npcdeck.ErrInvalidStatusTransition):
		return ErrInvalidNPCDeckStatusTransition
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newNPCDeckName(field, value string) (npcdeck.Name, input.Error) {
	name, err := npcdeck.NewName(value)
	switch {
	case errors.Is(err, npcdeck.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, npcdeck.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: npcdeck.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}
