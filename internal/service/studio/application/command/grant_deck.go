package command

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type GrantDeckHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[grantdeck.ID]
	// 入れるカードの公開 ID を内部 ID に引く
	cards    domain.Identifier[card.ID]
	getRules GetGameRuleFunc
	now      func() time.Time
}

func NewGrantDeckHandler(store domain.EventStore, identifier domain.Identifier[grantdeck.ID], cards domain.Identifier[card.ID], getRules GetGameRuleFunc, now func() time.Time) *GrantDeckHandler {
	return &GrantDeckHandler{store: store, identifier: identifier, cards: cards, getRules: getRules, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（内容は返さない。画面は詳細を読み直し、その revision を持つ）
type ChangedGrantDeck struct {
	ID       uuid.UUID
	Revision int64
}

// 空の配布デッキ（準備中）を作る。操作した人は context のオペレーター。入力の誤りは input.Errors、
// 使われている名前（状態によらず、すべての配布デッキの中で）なら ErrGrantDeckNameAlreadyInUse。
// revision は保存した最後のイベント（名前の登録）の位置（画面はここまで投影が進むのを待つ。名前の無い行を読まないため）
func (c *GrantDeckHandler) Register(ctx context.Context, nameValue string) (ChangedGrantDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedGrantDeck{}, ErrNotOperator
	}
	name, invalid := newGrantDeckName("name", nameValue)
	if invalid != nil {
		return ChangedGrantDeck{}, input.Errors{invalid}
	}
	// 名前のタグで衝突したら読み直して判断し直す（理由は CardHandler.register と同じ）
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedGrantDeck, error) {
		return c.registerOnce(ctx, operatorID, name)
	})
	if errors.Is(err, grantdeck.ErrNameAlreadyRegistered) {
		return ChangedGrantDeck{}, ErrGrantDeckNameAlreadyInUse
	}
	return registered, err
}

func (c *GrantDeckHandler) registerOnce(ctx context.Context, operatorID operator.ID, name grantdeck.Name) (ChangedGrantDeck, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ。持ち主のタグは読まない（これから発行する ID なので、イベントは無い）
	loaded, err := c.store.Load(ctx, grantdeck.GrantDeckNameTag(name))
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	now := c.now()
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedGrantDeck, error) {
		grantDeckID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return ChangedGrantDeck{}, err
		}
		nameState, err := grantdeck.EvolveGrantDeckName(grantDeckID, name, loaded)
		if err != nil {
			return ChangedGrantDeck{}, err
		}
		deckState := grantdeck.GrantDeckInitialState(grantDeckID)
		registered, err := grantdeck.DecideGrantDeckRegister(deckState, grantdeck.GrantDeckRegisterCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
		if err != nil {
			return ChangedGrantDeck{}, err
		}
		nameRegistered, err := grantdeck.DecideGrantDeckNameRegister(nameState, grantdeck.GrantDeckNameRegisterCommand{GrantDeckID: grantDeckID, Name: name}, now)
		if err != nil {
			return ChangedGrantDeck{}, err
		}
		versions, err := domain.MergeVersions(deckState, nameState)
		if err != nil {
			return ChangedGrantDeck{}, err
		}
		saved, err := c.store.Save(ctx, domain.SaveCondition{Write: versions}, append(registered, nameRegistered...))
		if err != nil {
			return ChangedGrantDeck{}, err
		}
		return ChangedGrantDeck{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
	})
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrGrantDeckNotFound、その時点より後に、操作が読む境界で
// この配布デッキが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前等）は revision を進めない。
// 名前・枚数は状態によらず変えられる（core#223。studio の編集と状態の仕様を見直すまで、いったん制限を外す）

// 名前を変える。入力の誤りは input.Errors、ほかの配布デッキが使っている名前は ErrGrantDeckNameAlreadyInUse。
// 書くのは名簿のタグだけなので、枚数・状態の変更とは衝突しない
func (c *GrantDeckHandler) Rename(ctx context.Context, id uuid.UUID, revision int64, nameValue string) (ChangedGrantDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedGrantDeck{}, ErrNotOperator
	}
	name, invalid := newGrantDeckName("name", nameValue)
	if invalid != nil {
		return ChangedGrantDeck{}, input.Errors{invalid}
	}
	grantDeckID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.GrantDeckName(grantDeckID, name), revision, func(state grantdeck.GrantDeckNameState) ([]domain.Event, error) {
		return grantdeck.DecideGrantDeckNameChange(state, grantdeck.GrantDeckNameChangeCommand{GrantDeckID: grantDeckID, Name: name, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedGrantDeck{}, grantDeckError(err)
	}
	return ChangedGrantDeck{ID: id, Revision: next}, nil
}

// 入力の誤り（cards.N.cardId の重複・無いカード、cards.N.count の範囲、一覧が長すぎる、変えた後の合計が決まりの枚数を超える）は
// input.Errors。ライフサイクルの状態によらず変えられ、入れるカードの状態も見ない（core#223）
func (c *GrantDeckHandler) SetCardCounts(ctx context.Context, id uuid.UUID, revision int64, cards []CardCountInput) (ChangedGrantDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedGrantDeck{}, ErrNotOperator
	}
	rules, err := c.getRules(ctx)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	requested, err := parseCardCounts(ctx, c.cards, rules, cards)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	grantDeckID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.GrantDeckSpec(grantDeckID), revision, func(deck grantdeck.GrantDeck) ([]domain.Event, error) {
		return grantdeck.DecideGrantDeckSetCardCounts(deck, grantdeck.GrantDeckSetCardCountsCommand{
			Set: requested.set, Remove: requested.remove, MatchSpec: rules, ChangedByOperatorID: operatorID,
		}, c.now())
	})
	if errors.Is(err, grantdeck.ErrTotalCountTooLarge) {
		return ChangedGrantDeck{}, input.Errors{&input.TotalTooLarge{Field: "cards", Max: rules.TotalCardCount.Int()}}
	}
	if err != nil {
		return ChangedGrantDeck{}, grantDeckError(err)
	}
	return ChangedGrantDeck{ID: id, Revision: next}, nil
}

// 公開中にする（使用不可からの公開し直しも）。カードの構成は見ない（合計・入っているカードが使えるかは、スターターセットで選ぶとき等に
// 確かめる。core#223）。公開中の数に上限は持たない（どれを配るかはスターターセットが決めるため）。すでに公開中なら変えずに成功する
func (c *GrantDeckHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedGrantDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedGrantDeck{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(deck grantdeck.GrantDeckLifecycle) ([]domain.Event, error) {
		return grantdeck.DecideGrantDeckPublish(deck, grantdeck.GrantDeckPublishCommand{PublishedByOperatorID: operatorID}, c.now())
	})
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidGrantDeckStatusTransition
func (c *GrantDeckHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedGrantDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedGrantDeck{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(deck grantdeck.GrantDeckLifecycle) ([]domain.Event, error) {
		return grantdeck.DecideGrantDeckRetire(deck, grantdeck.GrantDeckRetireCommand{RetiredByOperatorID: operatorID}, c.now())
	})
}

// 準備中のものだけ消せる（公開したものはスターターセットから使われうるため）。準備中でなければ ErrGrantDeckNotDraft。
// 名前も手放す（後でほかの配布デッキが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）
func (c *GrantDeckHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ErrNotOperator
	}
	grantDeckID, err := c.resolve(ctx, id)
	if err != nil {
		return err
	}
	_, err = boundary.RetryOnConflict(ctx, func() (struct{}, error) {
		return struct{}{}, c.deleteOnce(ctx, grantDeckID, revision, operatorID)
	})
	// 上限まで衝突し続けたのは、先に変えられたのと同じに扱う（boundary.Change と同じ）
	if errors.Is(err, domain.ErrConflict) {
		return ErrRevisionConflict
	}
	return grantDeckError(err)
}

// 性能・ライフサイクルの状態・名簿の持ち主の 3 つの境界を 1 回で読み、どれかが画面の見た時点より後に変わっていれば断る
// （削除はすべての面を終えるため。境界を複数使う操作は、数が少ないうちは boundary.Change に載せずそれぞれで書く。core#223 の決定 H）
func (c *GrantDeckHandler) deleteOnce(ctx context.Context, grantDeckID grantdeck.ID, revision int64, operatorID operator.ID) error {
	loaded, err := c.store.Load(ctx,
		grantdeck.GrantDeckSpecTag(grantDeckID), grantdeck.GrantDeckLifecycleTag(grantDeckID), grantdeck.GrantDeckNameOwnerTag(grantDeckID),
	)
	if err != nil {
		return err
	}
	specState, err := grantdeck.EvolveGrantDeck(grantdeck.GrantDeckSpecInitialState(grantDeckID), loaded)
	if err != nil {
		return err
	}
	deck, ok := specState.(grantdeck.GrantDeck)
	if !ok {
		return grantdeck.ErrGrantDeckNotFound
	}
	lifecycleState, err := grantdeck.EvolveGrantDeckLifecycle(grantdeck.GrantDeckLifecycleInitialState(grantDeckID), loaded)
	if err != nil {
		return err
	}
	lifecycle, ok := lifecycleState.(grantdeck.GrantDeckLifecycle)
	if !ok {
		return grantdeck.ErrGrantDeckNotFound
	}
	nameState, err := grantdeck.EvolveGrantDeckNameOwner(grantDeckID, loaded)
	if err != nil {
		return err
	}
	if deck.Position > revision || lifecycle.Position > revision || nameState.Position > revision {
		return ErrRevisionConflict
	}
	events, err := grantdeck.DecideGrantDeckDelete(deck, lifecycle, nameState, grantdeck.GrantDeckDeleteCommand{DeletedByOperatorID: operatorID}, c.now())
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

func (c *GrantDeckHandler) changeLifecycle(ctx context.Context, publicID uuid.UUID, revision int64, decide func(deck grantdeck.GrantDeckLifecycle) ([]domain.Event, error)) (ChangedGrantDeck, error) {
	grantDeckID, err := c.resolve(ctx, publicID)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.GrantDeckLifecycle(grantDeckID), revision, decide)
	if err != nil {
		return ChangedGrantDeck{}, grantDeckError(err)
	}
	return ChangedGrantDeck{ID: publicID, Revision: next}, nil
}

func (c *GrantDeckHandler) resolve(ctx context.Context, publicID uuid.UUID) (grantdeck.ID, error) {
	grantDeckID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrGrantDeckNotFound
	}
	return grantDeckID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func grantDeckError(err error) error {
	switch {
	case errors.Is(err, grantdeck.ErrGrantDeckNotFound):
		return ErrGrantDeckNotFound
	case errors.Is(err, grantdeck.ErrNameAlreadyRegistered):
		return ErrGrantDeckNameAlreadyInUse
	case errors.Is(err, grantdeck.ErrNotDraft):
		return ErrGrantDeckNotDraft
	case errors.Is(err, grantdeck.ErrInvalidStatusTransition):
		return ErrInvalidGrantDeckStatusTransition
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newGrantDeckName(field, value string) (grantdeck.Name, input.Error) {
	name, err := grantdeck.NewName(value)
	switch {
	case errors.Is(err, grantdeck.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, grantdeck.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: grantdeck.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}
