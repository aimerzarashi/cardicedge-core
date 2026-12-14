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

func NewGrantDeckHandler(
	store domain.EventStore,
	identifier domain.Identifier[grantdeck.ID],
	cards domain.Identifier[card.ID],
	getRules GetGameRuleFunc,
	now func() time.Time,
) *GrantDeckHandler {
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
	// 衝突のやり直しを取引の外で囲む理由と、名前のタグで衝突したら ID を発行し直して判断し直す理由は CardHandler.register と同じ
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedGrantDeck, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedGrantDeck, error) {
			grantDeckID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedGrantDeck{}, err
			}
			saved, err := boundary.ExecuteOnce(
				ctx, c.store, grantdeck.GrantDeckRegisterBoundary(grantDeckID, name),
				func(state grantdeck.GrantDeckRegisterState) ([]domain.Event, error) {
					return grantdeck.DecideGrantDeckRegister(state, grantdeck.GrantDeckRegisterCommand{
						GrantDeckID:            grantDeckID,
						PublicID:               publicID,
						Name:                   name,
						RegisteredByOperatorID: operatorID,
					}, c.now())
				},
			)
			if err != nil {
				return ChangedGrantDeck{}, err
			}
			return ChangedGrantDeck{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
	if err != nil {
		return ChangedGrantDeck{}, grantDeckError(err)
	}
	return registered, nil
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrGrantDeckNotFound、その時点より後に、操作が書く境界で
// この配布デッキが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前等）は revision を進めない。
// 名前・枚数は状態によらず変えられる（core#223）

// 名前を変える。入力の誤りは input.Errors、ほかの配布デッキが使っている名前は ErrGrantDeckNameAlreadyInUse。
// 書くのは名簿のタグだけなので、枚数・状態の変更とは衝突しない
func (c *GrantDeckHandler) Rename(
	ctx context.Context, id uuid.UUID, revision int64, nameValue string,
) (ChangedGrantDeck, error) {
	name, invalid := newGrantDeckName("name", nameValue)
	if invalid != nil {
		return ChangedGrantDeck{}, input.Errors{invalid}
	}
	operatorID, grantDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, grantdeck.GrantDeckRenameBoundary(grantDeckID, name), revision,
		func(state grantdeck.GrantDeckRenameState) ([]domain.Event, error) {
			return grantdeck.DecideGrantDeckRename(state, grantdeck.GrantDeckRenameCommand{
				GrantDeckID:         grantDeckID,
				Name:                name,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedGrantDeck{}, grantDeckError(err)
	}
	return ChangedGrantDeck{ID: id, Revision: next}, nil
}

// 入力の誤り（cards.N.cardId の重複・無いカード・新しく入れるカードで公開中でないもの、cards.N.count の範囲、一覧が長すぎる、
// 変えた後の合計が決まりの枚数を超える）は input.Errors。ライフサイクルの状態によらず変えられる（core#223）。
// 今入っているカードは使用不可になっていても残せる（2026-12-14 オーナー。core#228）
func (c *GrantDeckHandler) SetCardCounts(
	ctx context.Context, id uuid.UUID, revision int64, cards []CardCountInput,
) (ChangedGrantDeck, error) {
	rules, err := c.getRules(ctx)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	requested, err := parseCardCounts(ctx, c.cards, rules, cards)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	operatorID, grantDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, grantdeck.GrantDeckSetCardCountsBoundary(grantDeckID, requested.setCardIDs()), revision,
		func(state grantdeck.GrantDeckSetCardCountsState) ([]domain.Event, error) {
			return grantdeck.DecideGrantDeckSetCardCounts(state, grantdeck.GrantDeckSetCardCountsCommand{
				GrantDeckID:         grantDeckID,
				Set:                 requested.set,
				Remove:              requested.remove,
				MatchSpec:           rules,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if unavailable, ok := errors.AsType[*grantdeck.CardsUnavailableError](err); ok {
		return ChangedGrantDeck{}, requested.unavailable(unavailable.CardIDs)
	}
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
	operatorID, grantDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, grantdeck.GrantDeckPublishBoundary(grantDeckID), revision,
		func(state grantdeck.GrantDeckPublishState) ([]domain.Event, error) {
			return grantdeck.DecideGrantDeckPublish(state, grantdeck.GrantDeckPublishCommand{
				GrantDeckID:           grantDeckID,
				PublishedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedGrantDeck{}, grantDeckError(err)
	}
	return ChangedGrantDeck{ID: id, Revision: next}, nil
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidGrantDeckStatusTransition
func (c *GrantDeckHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedGrantDeck, error) {
	operatorID, grantDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedGrantDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, grantdeck.GrantDeckRetireBoundary(grantDeckID), revision,
		func(state grantdeck.GrantDeckRetireState) ([]domain.Event, error) {
			return grantdeck.DecideGrantDeckRetire(state, grantdeck.GrantDeckRetireCommand{
				GrantDeckID:         grantDeckID,
				RetiredByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedGrantDeck{}, grantDeckError(err)
	}
	return ChangedGrantDeck{ID: id, Revision: next}, nil
}

// 準備中のものだけ消せる（公開したものはスターターセットから使われうるため）。準備中でなければ ErrGrantDeckNotDraft。
// 名前も手放す（後でほかの配布デッキが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）。
// 性能・ライフサイクル・名前のどれかが画面の見た時点より後に変わっていれば断る（削除はすべての面を終えるため）
func (c *GrantDeckHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, grantDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return err
	}
	_, executed := boundary.ExecuteSince(
		ctx, c.store, grantdeck.GrantDeckDeleteBoundary(grantDeckID), revision,
		func(state grantdeck.GrantDeckDeleteState) ([]domain.Event, error) {
			return grantdeck.DecideGrantDeckDelete(state, grantdeck.GrantDeckDeleteCommand{
				GrantDeckID:         grantDeckID,
				DeletedByOperatorID: operatorID,
			}, c.now())
		},
	)
	return grantDeckError(executed)
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが boundary.ExecuteSince を直接呼ぶ理由は CardHandler.prepare と同じ
func (c *GrantDeckHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, grantdeck.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	grantDeckID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, grantDeckID, nil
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
