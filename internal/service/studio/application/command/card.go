package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// クリーチャー・アイテム・スペルは 1 つの entity（card）なので、ハンドラーも 1 つにする
// （v0.21.0 は種類ごとの集約とハンドラーで、3 種類に共通の操作は公開 ID から種類を引いて振り分けていた。core#222）
type CardHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[card.ID]
	now        func() time.Time
}

func NewCardHandler(store domain.EventStore, identifier domain.Identifier[card.ID], now func() time.Time) *CardHandler {
	return &CardHandler{store: store, identifier: identifier, now: now}
}

// presentation 層にドメインの型を見せないため、表示に要る値だけを返す
type RegisteredCreature struct {
	ID                    uuid.UUID
	Name                  string
	Cost                  int
	Rarity                string
	Elements              []string
	Attack                int
	HitPoints             int
	ItemRestrictions      []string
	PlacementRestrictions []string
	Effects               []Effect
	RegisteredAt          time.Time
	UpdatedAt             time.Time
	// 登録した直後の更新の番号。画面が公開する・使用不可にするときに、そのまま渡す
	Revision int64
}

type RegisteredItem struct {
	ID           uuid.UUID
	Name         string
	Cost         int
	Rarity       string
	Category     string
	Effects      []Effect
	RegisteredAt time.Time
	UpdatedAt    time.Time
	Revision     int64
}

type RegisteredSpell struct {
	ID     uuid.UUID
	Name   string
	Cost   int
	Rarity string
	// 登録の直後は効果なし
	Effect       SpellEffect
	RegisteredAt time.Time
	UpdatedAt    time.Time
	Revision     int64
}

// 変える操作の結果は、公開 ID と新しい revision だけにする（内容は返さない。画面は詳細を読み直し、その revision を持つ）
type ChangedCard struct {
	ID       uuid.UUID
	Revision int64
}

// 登録の 3 つの操作は、操作した人は context のオペレーター（認証ミドルウェアが載せる）。入力の誤りは input.Errors、
// 使われている名前なら ErrCardNameAlreadyInUse
func (c *CardHandler) RegisterCreature(ctx context.Context, nameValue string) (RegisteredCreature, error) {
	saved, err := c.register(ctx, nameValue, func(
		ctx context.Context, cardID card.ID, publicID uuid.UUID, name card.Name, operatorID operator.ID,
	) ([]domain.RecordedEvent, error) {
		return boundary.ExecuteOnce(
			ctx, c.store, card.CardRegisterCreatureBoundary(cardID, name),
			func(state card.CardRegisterCreatureState) ([]domain.Event, error) {
				return card.DecideCardRegisterCreature(state, card.CardRegisterCreatureCommand{
					CardID:                 cardID,
					PublicID:               publicID,
					Name:                   name,
					RegisteredByOperatorID: operatorID,
				}, c.now())
			},
		)
	})
	if err != nil {
		return RegisteredCreature{}, err
	}
	e, name, revision, err := registeredOf[*card.CardCreatureRegisteredEvent](saved)
	if err != nil {
		return RegisteredCreature{}, err
	}
	return RegisteredCreature{
		ID: e.PublicID, Name: name.String(), Cost: e.Cost.Int(), Rarity: e.Rarity.String(),
		Elements: e.Elements.Strings(), Attack: e.Attack.Int(), HitPoints: e.HitPoints.Int(),
		ItemRestrictions: e.ItemRestrictions.Strings(), PlacementRestrictions: e.PlacementRestrictions.Strings(),
		Effects:      effectsOf(e.Effects),
		RegisteredAt: e.OccurredAt, UpdatedAt: e.OccurredAt, Revision: revision,
	}, nil
}

func (c *CardHandler) RegisterItem(ctx context.Context, nameValue string) (RegisteredItem, error) {
	saved, err := c.register(ctx, nameValue, func(
		ctx context.Context, cardID card.ID, publicID uuid.UUID, name card.Name, operatorID operator.ID,
	) ([]domain.RecordedEvent, error) {
		return boundary.ExecuteOnce(
			ctx, c.store, card.CardRegisterItemBoundary(cardID, name),
			func(state card.CardRegisterItemState) ([]domain.Event, error) {
				return card.DecideCardRegisterItem(state, card.CardRegisterItemCommand{
					CardID:                 cardID,
					PublicID:               publicID,
					Name:                   name,
					RegisteredByOperatorID: operatorID,
				}, c.now())
			},
		)
	})
	if err != nil {
		return RegisteredItem{}, err
	}
	e, name, revision, err := registeredOf[*card.CardItemRegisteredEvent](saved)
	if err != nil {
		return RegisteredItem{}, err
	}
	return RegisteredItem{
		ID: e.PublicID, Name: name.String(), Cost: e.Cost.Int(), Rarity: e.Rarity.String(),
		Category: e.Category.String(), Effects: effectsOf(e.Effects),
		RegisteredAt: e.OccurredAt, UpdatedAt: e.OccurredAt, Revision: revision,
	}, nil
}

func (c *CardHandler) RegisterSpell(ctx context.Context, nameValue string) (RegisteredSpell, error) {
	saved, err := c.register(ctx, nameValue, func(
		ctx context.Context, cardID card.ID, publicID uuid.UUID, name card.Name, operatorID operator.ID,
	) ([]domain.RecordedEvent, error) {
		return boundary.ExecuteOnce(
			ctx, c.store, card.CardRegisterSpellBoundary(cardID, name),
			func(state card.CardRegisterSpellState) ([]domain.Event, error) {
				return card.DecideCardRegisterSpell(state, card.CardRegisterSpellCommand{
					CardID:                 cardID,
					PublicID:               publicID,
					Name:                   name,
					RegisteredByOperatorID: operatorID,
				}, c.now())
			},
		)
	})
	if err != nil {
		return RegisteredSpell{}, err
	}
	e, name, revision, err := registeredOf[*card.CardSpellRegisteredEvent](saved)
	if err != nil {
		return RegisteredSpell{}, err
	}
	return RegisteredSpell{
		ID: e.PublicID, Name: name.String(), Cost: e.Cost.Int(), Rarity: e.Rarity.String(),
		Effect:       spellEffectOf(e.Effect),
		RegisteredAt: e.OccurredAt, UpdatedAt: e.OccurredAt, Revision: revision,
	}, nil
}

type registerFunc func(
	ctx context.Context, cardID card.ID, publicID uuid.UUID, name card.Name, operatorID operator.ID,
) ([]domain.RecordedEvent, error)

// 衝突のやり直しを取引の外で囲む理由は OperatorHandler.register と同じ。名前のタグで衝突したら（同じ名前の登録・変更が同時に来た）、
// ID を発行し直して読み直し、判断し直す（判断し直すので名前の重なりは必ず確かめられ、登録には画面の revision も無いため、
// やり直しても後の操作が黙って勝つことはない）。返すのは保存したイベント
func (c *CardHandler) register(
	ctx context.Context, nameValue string, execute registerFunc,
) ([]domain.RecordedEvent, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return nil, ErrNotOperator
	}
	name, invalid := newCardName("name", nameValue)
	if invalid != nil {
		return nil, input.Errors{invalid}
	}
	saved, err := boundary.RetryOnConflict(ctx, func() ([]domain.RecordedEvent, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) ([]domain.RecordedEvent, error) {
			cardID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return nil, err
			}
			return execute(ctx, cardID, publicID, name, operatorID)
		})
	})
	if errors.Is(err, card.ErrCardNameAlreadyRegistered) {
		return nil, ErrCardNameAlreadyInUse
	}
	return saved, err
}

// 保存した登録のイベントから結果を作る（結果の性能を Decide の分岐から作り直さないため）。revision は保存した最後のイベント
// （名前の登録）の位置。画面はここまで投影が進むのを待つ（カードのイベントの位置だと、名前の無い行を読みうるため）
func registeredOf[E domain.Event](saved []domain.RecordedEvent) (E, card.Name, int64, error) {
	var registered E
	var named *card.CardNameRegisteredEvent
	found := false
	for _, recorded := range saved {
		switch e := recorded.Event.(type) {
		case E:
			registered, found = e, true
		case *card.CardNameRegisteredEvent:
			named = e
		}
	}
	if !found || named == nil {
		return registered, "", 0, fmt.Errorf("command: registered card events are missing: %d saved", len(saved))
	}
	return registered, named.Name, saved[len(saved)-1].Position, nil
}

// 変える操作は、どれも revision が画面で見た時点。無いカードは ErrCardNotFound、その時点より後に、操作が読む境界で
// このカードが変わっていれば ErrRevisionConflict。変わらない操作（同じ値等）は revision を進めない

// 公開中にする（準備中・使用不可から）。性能は見ない（効果の無いスペルも公開できる。使えるかは選ぶときに確かめる。core#223）
func (c *CardHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedCard, error) {
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardPublishBoundary(cardID), revision,
		func(state card.CardPublishState) ([]domain.Event, error) {
			return card.DecideCardPublish(state, card.CardPublishCommand{
				CardID:                cardID,
				PublishedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 使用不可にする（公開中から）。準備中からは ErrInvalidCardStatusTransition。デッキに入っていても使用不可にできる（core#223）
func (c *CardHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedCard, error) {
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardRetireBoundary(cardID), revision,
		func(state card.CardRetireState) ([]domain.Event, error) {
			return card.DecideCardRetire(state, card.CardRetireCommand{
				CardID:              cardID,
				RetiredByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 性能を変える操作は、どの状態のカードにもできる（公開した後に直せるようにする。core#223）

// 0 未満は input.Errors
func (c *CardHandler) ChangeCost(
	ctx context.Context, id uuid.UUID, revision int64, costValue int,
) (ChangedCard, error) {
	cost, err := card.NewCost(costValue)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.TooSmall{Field: "cost", Min: 0}}
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeCostBoundary(cardID), revision,
		func(state card.CardChangeCostState) ([]domain.Event, error) {
			return card.DecideCardChangeCost(state, card.CardChangeCostCommand{
				CardID:              cardID,
				Cost:                cost,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 値は GraphQL の enum から写すので、知らない値はコードの誤り。入力の形の誤りとして返す
func (c *CardHandler) ChangeRarity(
	ctx context.Context, id uuid.UUID, revision int64, rarityValue string,
) (ChangedCard, error) {
	rarity, err := card.NewRarity(rarityValue)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "rarity"}}
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeRarityBoundary(cardID), revision,
		func(state card.CardChangeRarityState) ([]domain.Event, error) {
			return card.DecideCardChangeRarity(state, card.CardChangeRarityCommand{
				CardID:              cardID,
				Rarity:              rarity,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 種類だけの性能を変える操作は、違う種類のカードを ErrCardNotFound にする

// 属性は 1 つ以上（無いときは Required）で、知らない値・無と他の属性の組み合わせ・重複は InvalidFormat
func (c *CardHandler) ChangeCreatureElements(
	ctx context.Context, id uuid.UUID, revision int64, elementValues []string,
) (ChangedCard, error) {
	elements, err := card.NewCreatureElements(elementValues)
	switch {
	case errors.Is(err, card.ErrCreatureElementsEmpty):
		return ChangedCard{}, input.Errors{&input.Required{Field: "elements"}}
	case err != nil:
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "elements"}}
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeCreatureElementsBoundary(cardID), revision,
		func(state card.CardChangeCreatureElementsState) ([]domain.Event, error) {
			return card.DecideCardChangeCreatureElements(state, card.CardChangeCreatureElementsCommand{
				CardID:              cardID,
				Elements:            elements,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 攻撃力は 0 未満、体力は 1 未満が input.Errors（両方が誤りならどちらも返す）
func (c *CardHandler) ChangeCreatureStats(
	ctx context.Context, id uuid.UUID, revision int64, attackValue, hitPointsValue int,
) (ChangedCard, error) {
	invalid := input.Errors{}
	attack, err := card.NewAttack(attackValue)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: "attack", Min: 0})
	}
	hitPoints, err := card.NewHitPoints(hitPointsValue)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: "hitPoints", Min: 1})
	}
	if len(invalid) > 0 {
		return ChangedCard{}, invalid
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeCreatureStatsBoundary(cardID), revision,
		func(state card.CardChangeCreatureStatsState) ([]domain.Event, error) {
			return card.DecideCardChangeCreatureStats(state, card.CardChangeCreatureStatsCommand{
				CardID:              cardID,
				Attack:              attack,
				HitPoints:           hitPoints,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 知らない属性・重複は input.Errors
func (c *CardHandler) ChangeCreaturePlacementRestrictions(
	ctx context.Context, id uuid.UUID, revision int64, values []string,
) (ChangedCard, error) {
	restrictions, err := card.NewPlacementRestrictions(values)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "placementRestrictions"}}
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeCreaturePlacementRestrictionsBoundary(cardID), revision,
		func(state card.CardChangeCreaturePlacementRestrictionsState) ([]domain.Event, error) {
			return card.DecideCardChangeCreaturePlacementRestrictions(
				state,
				card.CardChangeCreaturePlacementRestrictionsCommand{
					CardID:                cardID,
					PlacementRestrictions: restrictions,
					ChangedByOperatorID:   operatorID,
				},
				c.now(),
			)
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 知らない分類・重複は input.Errors
func (c *CardHandler) ChangeCreatureItemRestrictions(
	ctx context.Context, id uuid.UUID, revision int64, values []string,
) (ChangedCard, error) {
	restrictions, err := card.NewItemRestrictions(values)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "itemRestrictions"}}
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeCreatureItemRestrictionsBoundary(cardID), revision,
		func(state card.CardChangeCreatureItemRestrictionsState) ([]domain.Event, error) {
			return card.DecideCardChangeCreatureItemRestrictions(state, card.CardChangeCreatureItemRestrictionsCommand{
				CardID:              cardID,
				ItemRestrictions:    restrictions,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 変えた後の並びの全体を受け取る。種類と値の組み合わせの誤り・値の範囲・クリーチャーが持てない種類（effects.N）・
// 先に攻撃すると後に攻撃するの同時の指定（effects）は input.Errors。持てない種類の決まりは domain が持ち、
// ここは何番目かを入力の項目に写すためだけに表を引く
func (c *CardHandler) ChangeCreatureEffects(
	ctx context.Context, id uuid.UUID, revision int64, values []Effect,
) (ChangedCard, error) {
	effects, invalid := newEffects(values)
	if len(invalid) > 0 {
		return ChangedCard{}, invalid
	}
	allowed := card.CreatureAllowedEffectKinds()
	for i, candidate := range effects {
		if !slices.Contains(allowed, candidate.Kind()) {
			invalid = append(invalid, &input.InvalidFormat{Field: fmt.Sprintf("effects.%d", i)})
		}
	}
	if len(invalid) > 0 {
		return ChangedCard{}, invalid
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeCreatureEffectsBoundary(cardID), revision,
		func(state card.CardChangeCreatureEffectsState) ([]domain.Event, error) {
			return card.DecideCardChangeCreatureEffects(state, card.CardChangeCreatureEffectsCommand{
				CardID:              cardID,
				Effects:             effects,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if errors.Is(err, card.ErrCreatureEffectsConflicted) {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "effects"}}
	}
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 知らない値は input.Errors。今の効果を持てない分類は ErrItemEffectNotAllowed
func (c *CardHandler) ChangeItemCategory(
	ctx context.Context, id uuid.UUID, revision int64, categoryValue string,
) (ChangedCard, error) {
	category, err := card.NewItemCategory(categoryValue)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "category"}}
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeItemCategoryBoundary(cardID), revision,
		func(state card.CardChangeItemCategoryState) ([]domain.Event, error) {
			return card.DecideCardChangeItemCategory(state, card.CardChangeItemCategoryCommand{
				CardID:              cardID,
				Category:            category,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 変えた後の並びの全体を受け取る。種類と値の組み合わせ・値の範囲の誤りは input.Errors、今の分類で持てない効果は ErrItemEffectNotAllowed
func (c *CardHandler) ChangeItemEffects(
	ctx context.Context, id uuid.UUID, revision int64, values []Effect,
) (ChangedCard, error) {
	effects, invalid := newEffects(values)
	if len(invalid) > 0 {
		return ChangedCard{}, invalid
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeItemEffectsBoundary(cardID), revision,
		func(state card.CardChangeItemEffectsState) ([]domain.Event, error) {
			return card.DecideCardChangeItemEffects(state, card.CardChangeItemEffectsCommand{
				CardID:              cardID,
				Effects:             effects,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 変えた後の効果の全体を受け取り、どの種類も無ければ効果なしにする。値が下限より小さいのは input.Errors
// （項目は effect.drawCards.count・effect.gainMagic.perLap・effect.multipleDice.count・effect.multipleDice.turns・
// effect.fixedDice.value・effect.fixedDice.turns・effect.damage.amount）。種類が 2 つ以上あるのはコードの誤り（presentation 層が 1 つだけを渡す）
func (c *CardHandler) ChangeSpellEffect(
	ctx context.Context, id uuid.UUID, revision int64, value SpellEffect,
) (ChangedCard, error) {
	spellEffect, err := newSpellEffect(value)
	if err != nil {
		return ChangedCard{}, err
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardChangeSpellEffectBoundary(cardID), revision,
		func(state card.CardChangeSpellEffectState) ([]domain.Event, error) {
			return card.DecideCardChangeSpellEffect(state, card.CardChangeSpellEffectCommand{
				CardID:              cardID,
				Effect:              spellEffect,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 名前を変える。どの状態のカードでも変えられる。入力の誤りは input.Errors、ほかのカードが使っている名前は ErrCardNameAlreadyInUse。
// 書くのは名簿のタグ（カードの名前・前の名前・新しい名前）だけなので、性能の変更とは衝突しない
func (c *CardHandler) Rename(ctx context.Context, id uuid.UUID, revision int64, nameValue string) (ChangedCard, error) {
	name, invalid := newCardName("name", nameValue)
	if invalid != nil {
		return ChangedCard{}, input.Errors{invalid}
	}
	operatorID, cardID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, card.CardRenameBoundary(cardID, name), revision,
		func(state card.CardRenameState) ([]domain.Event, error) {
			return card.DecideCardRename(state, card.CardRenameCommand{
				CardID:              cardID,
				Name:                name,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if errors.Is(err, card.ErrCardNameAlreadyRegistered) {
		return ChangedCard{}, ErrCardNameAlreadyInUse
	}
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	return ChangedCard{ID: id, Revision: next}, nil
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。境界・Decide・結果はコマンドごとに違うので、
// 各メソッドが boundary.ExecuteSince を直接呼び、結果も自分で返す（境界を作る関数と Decide を 1 つの汎用の関数に渡す形は、
// 1 つの操作の流れが上から下に追えず、結果を返さない削除にも結果を作らせていたため。2026-12-14 オーナー）
func (c *CardHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, card.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	cardID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, cardID, nil
}

func (c *CardHandler) resolve(ctx context.Context, publicID uuid.UUID) (card.ID, error) {
	cardID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrCardNotFound
	}
	return cardID, err
}

func changeError(err error) error {
	switch {
	case errors.Is(err, card.ErrNotCreature),
		errors.Is(err, card.ErrNotItem),
		errors.Is(err, card.ErrNotSpell),
		errors.Is(err, card.ErrCardNotFound):
		return ErrCardNotFound
	case errors.Is(err, card.ErrInvalidStatusTransition):
		return ErrInvalidCardStatusTransition
	case errors.Is(err, card.ErrItemEffectNotAllowed):
		return ErrItemEffectNotAllowed
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newCardName(field, value string) (card.Name, input.Error) {
	name, err := card.NewName(value)
	switch {
	case errors.Is(err, card.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, card.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: card.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}
