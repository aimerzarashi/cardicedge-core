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

func NewNPCDeckHandler(
	store domain.EventStore,
	identifier domain.Identifier[npcdeck.ID],
	cards domain.Identifier[card.ID],
	getRules GetGameRuleFunc,
	now func() time.Time,
) *NPCDeckHandler {
	return &NPCDeckHandler{store: store, identifier: identifier, cards: cards, getRules: getRules, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（内容は返さない。画面は詳細を読み直し、その revision を持つ）
type ChangedNPCDeck struct {
	ID       uuid.UUID
	Revision int64
}

// 空の NPC のデッキ（準備中）を作る。操作した人は context のオペレーター。入力の誤りは input.Errors、
// 使われている名前（状態によらず、すべての NPC のデッキの中で）なら ErrNPCDeckNameAlreadyInUse。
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
	// 衝突のやり直しを取引の外で囲む理由と、名前のタグで衝突したら ID を発行し直して判断し直す理由は CardHandler.register と同じ
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedNPCDeck, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedNPCDeck, error) {
			npcDeckID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedNPCDeck{}, err
			}
			saved, err := boundary.ExecuteOnce(
				ctx, c.store, npcdeck.NPCDeckRegisterBoundary(npcDeckID, name),
				func(state npcdeck.NPCDeckRegisterState) ([]domain.Event, error) {
					return npcdeck.DecideNPCDeckRegister(state, npcdeck.NPCDeckRegisterCommand{
						NPCDeckID:              npcDeckID,
						PublicID:               publicID,
						Name:                   name,
						RegisteredByOperatorID: operatorID,
					}, c.now())
				},
			)
			if err != nil {
				return ChangedNPCDeck{}, err
			}
			return ChangedNPCDeck{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
	if err != nil {
		return ChangedNPCDeck{}, npcDeckError(err)
	}
	return registered, nil
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrNPCDeckNotFound、その時点より後に、操作が書く境界で
// この NPC のデッキが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前等）は revision を進めない。
// 名前・枚数は状態によらず変えられる（core#223）

// 名前を変える。入力の誤りは input.Errors、ほかの NPC のデッキが使っている名前は ErrNPCDeckNameAlreadyInUse。
// 書くのは名簿のタグだけなので、枚数・状態の変更とは衝突しない
func (c *NPCDeckHandler) Rename(
	ctx context.Context, id uuid.UUID, revision int64, nameValue string,
) (ChangedNPCDeck, error) {
	name, invalid := newNPCDeckName("name", nameValue)
	if invalid != nil {
		return ChangedNPCDeck{}, input.Errors{invalid}
	}
	operatorID, npcDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, npcdeck.NPCDeckRenameBoundary(npcDeckID, name), revision,
		func(state npcdeck.NPCDeckRenameState) ([]domain.Event, error) {
			return npcdeck.DecideNPCDeckRename(state, npcdeck.NPCDeckRenameCommand{
				NPCDeckID:           npcDeckID,
				Name:                name,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedNPCDeck{}, npcDeckError(err)
	}
	return ChangedNPCDeck{ID: id, Revision: next}, nil
}

// 入力の誤り（cards.N.cardId の重複・無いカード・新しく入れるカードで公開中でないもの、cards.N.count の範囲、一覧が長すぎる、
// 変えた後の合計が決まりの枚数を超える）は input.Errors。ライフサイクルの状態によらず変えられる（core#223）。
// 今入っているカードは使用不可になっていても残せる（2026-12-14 オーナー。core#228）
func (c *NPCDeckHandler) SetCardCounts(
	ctx context.Context, id uuid.UUID, revision int64, cards []CardCountInput,
) (ChangedNPCDeck, error) {
	rules, err := c.getRules(ctx)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	requested, err := parseCardCounts(ctx, c.cards, rules, cards)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	operatorID, npcDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, npcdeck.NPCDeckSetCardCountsBoundary(npcDeckID, requested.setCardIDs()), revision,
		func(state npcdeck.NPCDeckSetCardCountsState) ([]domain.Event, error) {
			return npcdeck.DecideNPCDeckSetCardCounts(state, npcdeck.NPCDeckSetCardCountsCommand{
				NPCDeckID:           npcDeckID,
				Set:                 requested.set,
				Remove:              requested.remove,
				MatchSpec:           rules,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if unavailable, ok := errors.AsType[*npcdeck.CardsUnavailableError](err); ok {
		return ChangedNPCDeck{}, requested.unavailable(unavailable.CardIDs)
	}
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
	operatorID, npcDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, npcdeck.NPCDeckPublishBoundary(npcDeckID), revision,
		func(state npcdeck.NPCDeckPublishState) ([]domain.Event, error) {
			return npcdeck.DecideNPCDeckPublish(state, npcdeck.NPCDeckPublishCommand{
				NPCDeckID:             npcDeckID,
				PublishedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedNPCDeck{}, npcDeckError(err)
	}
	return ChangedNPCDeck{ID: id, Revision: next}, nil
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidNPCDeckStatusTransition
func (c *NPCDeckHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCDeck, error) {
	operatorID, npcDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCDeck{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, npcdeck.NPCDeckRetireBoundary(npcDeckID), revision,
		func(state npcdeck.NPCDeckRetireState) ([]domain.Event, error) {
			return npcdeck.DecideNPCDeckRetire(state, npcdeck.NPCDeckRetireCommand{
				NPCDeckID:           npcDeckID,
				RetiredByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedNPCDeck{}, npcDeckError(err)
	}
	return ChangedNPCDeck{ID: id, Revision: next}, nil
}

// 準備中のものだけ消せる（公開したものは NPC のアバターから使われうるため）。準備中でなければ ErrNPCDeckNotDraft。
// 名前も手放す（後でほかの NPC のデッキが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）。
// 性能・ライフサイクル・名前のどれかが画面の見た時点より後に変わっていれば断る（削除はすべての面を終えるため）
func (c *NPCDeckHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, npcDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return err
	}
	_, executed := boundary.ExecuteSince(
		ctx, c.store, npcdeck.NPCDeckDeleteBoundary(npcDeckID), revision,
		func(state npcdeck.NPCDeckDeleteState) ([]domain.Event, error) {
			return npcdeck.DecideNPCDeckDelete(state, npcdeck.NPCDeckDeleteCommand{
				NPCDeckID:           npcDeckID,
				DeletedByOperatorID: operatorID,
			}, c.now())
		},
	)
	return npcDeckError(executed)
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが boundary.ExecuteSince を直接呼ぶ理由は CardHandler.prepare と同じ
func (c *NPCDeckHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, npcdeck.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	npcDeckID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, npcDeckID, nil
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
