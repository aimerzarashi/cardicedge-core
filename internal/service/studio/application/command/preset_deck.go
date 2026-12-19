package command

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type PresetDeckHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[presetdeck.ID]
	// 入れるカードの公開 ID を内部 ID に引く
	cards    domain.Identifier[card.ID]
	getRules GetGameRuleFunc
	now      func() time.Time
}

func NewPresetDeckHandler(
	store domain.EventStore,
	identifier domain.Identifier[presetdeck.ID],
	cards domain.Identifier[card.ID],
	getRules GetGameRuleFunc,
	now func() time.Time,
) *PresetDeckHandler {
	return &PresetDeckHandler{store: store, identifier: identifier, cards: cards, getRules: getRules, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（内容は返さない。画面は詳細を読み直し、その revision を持つ）
type ChangedPresetDeck struct {
	ID       uuid.UUID
	Revision int64
}

// 空のプリセットデッキ（使用可・未公開）を作る。操作した人は context のオペレーター。入力の誤りは input.Errors、
// 使われている名前（公開・使用可否によらず、すべてのプリセットデッキの中で）なら ErrPresetDeckNameAlreadyInUse。
// revision は名前も持つ登録のイベントの位置
func (c *PresetDeckHandler) Register(ctx context.Context, nameValue string) (ChangedPresetDeck, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedPresetDeck{}, ErrNotOperator
	}
	name, invalid := newPresetDeckName("name", nameValue)
	if invalid != nil {
		return ChangedPresetDeck{}, input.Errors{invalid}
	}
	// 衝突のやり直しを取引の外で囲む理由と、名前のタグで衝突したら ID を発行し直して判断し直す理由は CardHandler.register と同じ
	registered, err := domain.RetryOnConflict(ctx, func() (ChangedPresetDeck, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedPresetDeck, error) {
			presetDeckID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedPresetDeck{}, err
			}
			command := presetdeck.RegisterCommand{
				PresetDeckID:           presetDeckID,
				PublicID:               publicID,
				Name:                   name,
				RegisteredByOperatorID: operatorID,
			}
			saved, err := domain.ExecuteOnce(ctx, c.store, command, c.now())
			if err != nil {
				return ChangedPresetDeck{}, err
			}
			return ChangedPresetDeck{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
	if err != nil {
		return ChangedPresetDeck{}, presetDeckError(err)
	}
	return registered, nil
}

// 変える・消す操作は、どれも revision が画面で見た時点。登録していなければ ErrPresetDeckNotFound、削除したなら ErrPresetDeckDeleted、
// その時点より後に、操作が読むタグでこのプリセットデッキが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前等）は revision を進めない。
// 名前・枚数は状態によらず変えられる（core#223）

// 名前を変える。入力の誤りは input.Errors、ほかのプリセットデッキが使っている名前は ErrPresetDeckNameAlreadyInUse。
// 読むのはライフサイクルと名簿のタグだけで、書くのは名簿のタグだけなので、枚数の変更とは衝突しない
func (c *PresetDeckHandler) Rename(
	ctx context.Context, id uuid.UUID, revision int64, nameValue string,
) (ChangedPresetDeck, error) {
	name, invalid := newPresetDeckName("name", nameValue)
	if invalid != nil {
		return ChangedPresetDeck{}, input.Errors{invalid}
	}
	operatorID, presetDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	command := presetdeck.RenameCommand{
		PresetDeckID:        presetDeckID,
		Name:                name,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedPresetDeck{}, presetDeckError(err)
	}
	return ChangedPresetDeck{ID: id, Revision: next}, nil
}

// 入力の誤り（cards.N.cardId の重複・無いカード・新しく入れるカードで使用不可のもの、cards.N.count の範囲、一覧が長すぎる、
// 変えた後の合計が決まりの枚数を超える）は input.Errors。ライフサイクルの状態によらず変えられる（core#223）。
// 今入っているカードは使用不可になっていても残せる（core#231）
func (c *PresetDeckHandler) SetCardCounts(
	ctx context.Context, id uuid.UUID, revision int64, cards []CardCountInput,
) (ChangedPresetDeck, error) {
	_, rules, err := c.getRules(ctx)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	requested, err := parseCardCounts(ctx, c.cards, rules, cards)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	operatorID, presetDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	command := presetdeck.SetCardCountsCommand{
		PresetDeckID:        presetDeckID,
		Set:                 requested.set,
		Remove:              requested.remove,
		MatchSpec:           rules,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if unavailable, ok := errors.AsType[*presetdeck.CardsUnavailableError](err); ok {
		return ChangedPresetDeck{}, requested.unavailable(unavailable.CardIDs)
	}
	if errors.Is(err, presetdeck.ErrTotalCountTooLarge) {
		return ChangedPresetDeck{}, input.Errors{&input.TotalTooLarge{Field: "cards", Max: rules.TotalCardCount.Int()}}
	}
	if err != nil {
		return ChangedPresetDeck{}, presetDeckError(err)
	}
	return ChangedPresetDeck{ID: id, Revision: next}, nil
}

// 公開する（今の姿の Snapshot を出す）。使用可なら、満たしていない条件のすべてを *NotPublishableError で返す。
// 公開する中身が画面の見た時点より後に変わっていれば断る
func (c *PresetDeckHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedPresetDeck, error) {
	operatorID, presetDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	gameRuleID, _, err := c.getRules(ctx)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	// 参照先のタグは読む前に要るので、入っているカードを先に読む。この後に変わっていれば、判断が先に変えられたとして断る
	loaded, err := c.store.Load(ctx, presetdeck.SpecTag(presetDeckID))
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	cards, err := presetdeck.EvolveCards(presetDeckID, loaded)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	command := presetdeck.PublishCommand{
		PresetDeckID:          presetDeckID,
		CardIDs:               slices.Sorted(maps.Keys(cards)),
		GameRuleID:            gameRuleID,
		PublishedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if refused, ok := errors.AsType[*presetdeck.NotPublishableError](err); ok {
		return ChangedPresetDeck{}, c.notPublishable(ctx, refused.Problems)
	}
	if err != nil {
		return ChangedPresetDeck{}, presetDeckError(err)
	}
	return ChangedPresetDeck{ID: id, Revision: next}, nil
}

// 使用可否を変える。同じ値なら変えずに成功する。参照しているマスタがあっても断らない（参照する側が、公開するときに確かめるため。core#231）
func (c *PresetDeckHandler) ChangeAvailability(
	ctx context.Context, id uuid.UUID, revision int64, availabilityValue string,
) (ChangedPresetDeck, error) {
	availability, err := master.NewAvailability(availabilityValue)
	if err != nil {
		return ChangedPresetDeck{}, input.Errors{&input.InvalidFormat{Field: "availability"}}
	}
	operatorID, presetDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedPresetDeck{}, err
	}
	command := presetdeck.ChangeAvailabilityCommand{
		PresetDeckID:        presetDeckID,
		Availability:        availability,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedPresetDeck{}, presetDeckError(err)
	}
	return ChangedPresetDeck{ID: id, Revision: next}, nil
}

// 公開したことが無いものだけ消せる（公開したものはスターターセットから使われうるため）。公開したことがあれば ErrPresetDeckAlreadyPublished。
// 名前も手放す（後でほかのプリセットデッキが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）。
// 性能・ライフサイクル・名前のどれかが画面の見た時点より後に変わっていれば断る（削除はすべての面を終えるため）
func (c *PresetDeckHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, presetDeckID, err := c.prepare(ctx, id)
	if err != nil {
		return err
	}
	command := presetdeck.DeleteCommand{PresetDeckID: presetDeckID, DeletedByOperatorID: operatorID}
	_, executed := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	return presetDeckError(executed)
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが domain.ExecuteSince を直接呼ぶ理由は CardHandler.prepare と同じ
func (c *PresetDeckHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, presetdeck.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	presetDeckID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, presetDeckID, nil
}

func (c *PresetDeckHandler) resolve(ctx context.Context, publicID uuid.UUID) (presetdeck.ID, error) {
	presetDeckID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrPresetDeckNotFound
	}
	return presetDeckID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func presetDeckError(err error) error {
	switch {
	case errors.Is(err, presetdeck.ErrPresetDeckNotFound):
		return ErrPresetDeckNotFound
	case errors.Is(err, presetdeck.ErrPresetDeckDeleted):
		return ErrPresetDeckDeleted
	case errors.Is(err, presetdeck.ErrNameAlreadyRegistered):
		return ErrPresetDeckNameAlreadyInUse
	case errors.Is(err, presetdeck.ErrAlreadyPublished):
		return ErrPresetDeckAlreadyPublished
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newPresetDeckName(field, value string) (presetdeck.Name, input.Error) {
	name, err := presetdeck.NewName(value)
	switch {
	case errors.Is(err, presetdeck.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, presetdeck.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: presetdeck.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}

func (c *PresetDeckHandler) notPublishable(ctx context.Context, refused []presetdeck.PublishProblem) error {
	problems := make([]PublishProblem, 0, len(refused))
	for _, problem := range refused {
		switch found := problem.(type) {
		case presetdeck.TotalCardCountMismatched:
			problems = append(problems, DeckTotalCardCountMismatched{
				TotalCount: found.TotalCount, RequiredCount: found.RequiredCount,
			})
		case presetdeck.CardDuplicatesExceeded:
			cards, err := cardReferences(ctx, c.store, c.cards, found.CardIDs)
			if err != nil {
				return err
			}
			problems = append(problems, DeckCardDuplicatesExceeded{Cards: cards, MaxCount: found.MaxCount})
		case presetdeck.CardsUnavailable:
			cards, err := cardReferences(ctx, c.store, c.cards, found.CardIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnavailable{References: cards})
		case presetdeck.CardsUnpublished:
			cards, err := cardReferences(ctx, c.store, c.cards, found.CardIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnpublished{References: cards})
		default:
			return fmt.Errorf("command: unknown publish problem: %T", problem)
		}
	}
	return &NotPublishableError{Problems: problems}
}
