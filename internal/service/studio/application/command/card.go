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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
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
	registered, err := c.register(ctx, nameValue, func(state card.CardState, publicID uuid.UUID, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardRegisterCreature(state, card.CardRegisterCreatureCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
	})
	if err != nil {
		return RegisteredCreature{}, err
	}
	spec, ok := registered.card.Spec.(card.CreatureSpec)
	if !ok {
		return RegisteredCreature{}, fmt.Errorf("command: registered creature has %T", registered.card.Spec)
	}
	return RegisteredCreature{
		ID: registered.card.PublicID, Name: registered.name.String(), Cost: registered.card.Cost.Int(), Rarity: registered.card.Rarity.String(),
		Elements: spec.Elements.Strings(), Attack: spec.Attack.Int(), HitPoints: spec.HitPoints.Int(),
		ItemRestrictions: spec.ItemRestrictions.Strings(), PlacementRestrictions: spec.PlacementRestrictions.Strings(), Effects: effectsOf(spec.Effects),
		RegisteredAt: registered.at, UpdatedAt: registered.at, Revision: registered.card.Position,
	}, nil
}

func (c *CardHandler) RegisterItem(ctx context.Context, nameValue string) (RegisteredItem, error) {
	registered, err := c.register(ctx, nameValue, func(state card.CardState, publicID uuid.UUID, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardRegisterItem(state, card.CardRegisterItemCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
	})
	if err != nil {
		return RegisteredItem{}, err
	}
	spec, ok := registered.card.Spec.(card.ItemSpec)
	if !ok {
		return RegisteredItem{}, fmt.Errorf("command: registered item has %T", registered.card.Spec)
	}
	return RegisteredItem{
		ID: registered.card.PublicID, Name: registered.name.String(), Cost: registered.card.Cost.Int(), Rarity: registered.card.Rarity.String(),
		Category: spec.Category.String(), Effects: effectsOf(spec.Effects),
		RegisteredAt: registered.at, UpdatedAt: registered.at, Revision: registered.card.Position,
	}, nil
}

func (c *CardHandler) RegisterSpell(ctx context.Context, nameValue string) (RegisteredSpell, error) {
	registered, err := c.register(ctx, nameValue, func(state card.CardState, publicID uuid.UUID, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardRegisterSpell(state, card.CardRegisterSpellCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
	})
	if err != nil {
		return RegisteredSpell{}, err
	}
	spec, ok := registered.card.Spec.(card.SpellSpec)
	if !ok {
		return RegisteredSpell{}, fmt.Errorf("command: registered spell has %T", registered.card.Spec)
	}
	return RegisteredSpell{
		ID: registered.card.PublicID, Name: registered.name.String(), Cost: registered.card.Cost.Int(), Rarity: registered.card.Rarity.String(),
		Effect:       spellEffectOf(spec.Effect),
		RegisteredAt: registered.at, UpdatedAt: registered.at, Revision: registered.card.Position,
	}, nil
}

type registeredCard struct {
	card card.Card
	name card.Name
	// 結果の日時は Decide に渡した時刻（イベントの発生時刻。State は登録した日時を持たないため、State から読まない）
	at time.Time
}

type registerDecideFunc func(state card.CardState, publicID uuid.UUID, operatorID operator.ID, now time.Time) ([]domain.Event, error)

// 登録のイベントと名前の登録のイベントを 1 回で保存する（名前のタグの取り合いで、同じ名前の同時の登録は 1 つだけが通る）
func (c *CardHandler) register(ctx context.Context, nameValue string, decide registerDecideFunc) (registeredCard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return registeredCard{}, ErrNotOperator
	}
	name, invalid := newCardName("name", nameValue)
	if invalid != nil {
		return registeredCard{}, input.Errors{invalid}
	}
	// 取引の外で読む理由は OperatorHandler.register と同じ
	loaded, err := c.store.Load(ctx, card.CardNameTag(name))
	if err != nil {
		return registeredCard{}, err
	}
	nameState, err := card.EvolveCardName(name, loaded)
	if err != nil {
		return registeredCard{}, err
	}
	now := c.now()
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	registered, err := rdb.Transact(ctx, func(ctx context.Context) (registeredCard, error) {
		cardID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return registeredCard{}, err
		}
		cardState := card.CardInitialState(cardID)
		events, err := decide(cardState, publicID, operatorID, now)
		if err != nil {
			return registeredCard{}, err
		}
		nameRegistered, err := card.DecideCardNameRegister(nameState, card.CardNameRegisterCommand{CardID: cardID, Name: name}, now)
		if err != nil {
			return registeredCard{}, err
		}
		versions, err := domain.MergeVersions(cardState, nameState)
		if err != nil {
			return registeredCard{}, err
		}
		saved, err := c.store.Save(ctx, versions, append(events, nameRegistered...))
		if err != nil {
			return registeredCard{}, err
		}
		// 結果の性能を Decide の分岐から作り直さないよう、保存したイベントを初期状態に当てる（revision になる位置も、ここで決まる）
		next, err := card.EvolveCard(cardState, saved)
		if err != nil {
			return registeredCard{}, err
		}
		return registeredCard{card: next.(card.Card), name: name, at: now}, nil
	})
	// 同じ名前の登録が同時に来て先を越されたのも、名前が使われていたのと同じ
	if errors.Is(err, card.ErrCardNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
		return registeredCard{}, ErrCardNameAlreadyInUse
	}
	if err != nil {
		return registeredCard{}, err
	}
	return registered, nil
}

// 変える操作は、どれも revision が画面で見たカードの更新の番号。無いカードは ErrCardNotFound、画面を開いた後にほかの操作で
// 変わっていれば ErrRevisionConflict。変わらない操作（同じ値等）は revision を進めない

// 公開中にする（準備中・使用不可から）。効果の無いスペルは ErrSpellEffectRequired
func (c *CardHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedCard, error) {
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardPublish(state, card.CardPublishCommand{PublishedByOperatorID: operatorID}, now)
	})
}

// 使用不可にする（公開中から）。準備中からは ErrInvalidCardStatusTransition
func (c *CardHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedCard, error) {
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardRetire(state, card.CardRetireCommand{RetiredByOperatorID: operatorID}, now)
	})
}

// 性能を変える操作は、どれも準備中だけ（違えば ErrCardNotDraft）

// 0 未満は input.Errors
func (c *CardHandler) ChangeCost(ctx context.Context, id uuid.UUID, revision int64, costValue int) (ChangedCard, error) {
	cost, err := card.NewCost(costValue)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.TooSmall{Field: "cost", Min: 0}}
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeCost(state, card.CardChangeCostCommand{Cost: cost, ChangedByOperatorID: operatorID}, now)
	})
}

// 値は GraphQL の enum から写すので、知らない値はコードの誤り。入力の形の誤りとして返す
func (c *CardHandler) ChangeRarity(ctx context.Context, id uuid.UUID, revision int64, rarityValue string) (ChangedCard, error) {
	rarity, err := card.NewRarity(rarityValue)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "rarity"}}
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeRarity(state, card.CardChangeRarityCommand{Rarity: rarity, ChangedByOperatorID: operatorID}, now)
	})
}

// 種類だけの性能を変える操作は、違う種類のカードを ErrCardNotFound にする

// 属性は 1 つ以上（無いときは Required）で、知らない値・無と他の属性の組み合わせ・重複は InvalidFormat
func (c *CardHandler) ChangeCreatureElements(ctx context.Context, id uuid.UUID, revision int64, elementValues []string) (ChangedCard, error) {
	elements, err := card.NewCreatureElements(elementValues)
	switch {
	case errors.Is(err, card.ErrCreatureElementsEmpty):
		return ChangedCard{}, input.Errors{&input.Required{Field: "elements"}}
	case err != nil:
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "elements"}}
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeCreatureElements(state, card.CardChangeCreatureElementsCommand{Elements: elements, ChangedByOperatorID: operatorID}, now)
	})
}

// 攻撃力は 0 未満、体力は 1 未満が input.Errors（両方が誤りならどちらも返す）
func (c *CardHandler) ChangeCreatureStats(ctx context.Context, id uuid.UUID, revision int64, attackValue, hitPointsValue int) (ChangedCard, error) {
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
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeCreatureStats(state, card.CardChangeCreatureStatsCommand{Attack: attack, HitPoints: hitPoints, ChangedByOperatorID: operatorID}, now)
	})
}

// 知らない属性・重複は input.Errors
func (c *CardHandler) ChangeCreaturePlacementRestrictions(ctx context.Context, id uuid.UUID, revision int64, values []string) (ChangedCard, error) {
	restrictions, err := card.NewPlacementRestrictions(values)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "placementRestrictions"}}
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeCreaturePlacementRestrictions(state, card.CardChangeCreaturePlacementRestrictionsCommand{PlacementRestrictions: restrictions, ChangedByOperatorID: operatorID}, now)
	})
}

// 知らない分類・重複は input.Errors
func (c *CardHandler) ChangeCreatureItemRestrictions(ctx context.Context, id uuid.UUID, revision int64, values []string) (ChangedCard, error) {
	restrictions, err := card.NewItemRestrictions(values)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "itemRestrictions"}}
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeCreatureItemRestrictions(state, card.CardChangeCreatureItemRestrictionsCommand{ItemRestrictions: restrictions, ChangedByOperatorID: operatorID}, now)
	})
}

// 変えた後の並びの全体を受け取る。種類と値の組み合わせの誤り・値の範囲・クリーチャーが持てない種類（effects.N）・
// 先に攻撃すると後に攻撃するの同時の指定（effects）は input.Errors。持てない種類の決まりは domain が持ち、
// ここは何番目かを入力の項目に写すためだけに表を引く
func (c *CardHandler) ChangeCreatureEffects(ctx context.Context, id uuid.UUID, revision int64, values []Effect) (ChangedCard, error) {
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
	changed, err := c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeCreatureEffects(state, card.CardChangeCreatureEffectsCommand{Effects: effects, ChangedByOperatorID: operatorID}, now)
	})
	if errors.Is(err, card.ErrCreatureEffectsConflicted) {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "effects"}}
	}
	return changed, err
}

// 知らない値は input.Errors。今の効果を持てない分類は ErrItemEffectNotAllowed
func (c *CardHandler) ChangeItemCategory(ctx context.Context, id uuid.UUID, revision int64, categoryValue string) (ChangedCard, error) {
	category, err := card.NewItemCategory(categoryValue)
	if err != nil {
		return ChangedCard{}, input.Errors{&input.InvalidFormat{Field: "category"}}
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeItemCategory(state, card.CardChangeItemCategoryCommand{Category: category, ChangedByOperatorID: operatorID}, now)
	})
}

// 変えた後の並びの全体を受け取る。種類と値の組み合わせ・値の範囲の誤りは input.Errors、今の分類で持てない効果は ErrItemEffectNotAllowed
func (c *CardHandler) ChangeItemEffects(ctx context.Context, id uuid.UUID, revision int64, values []Effect) (ChangedCard, error) {
	effects, invalid := newEffects(values)
	if len(invalid) > 0 {
		return ChangedCard{}, invalid
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeItemEffects(state, card.CardChangeItemEffectsCommand{Effects: effects, ChangedByOperatorID: operatorID}, now)
	})
}

// スペルの効果の入力・結果。種類ごとの値のどれか 1 つだけを持ち、どれも無ければ効果なし（domain の effect.SpellEffect と同じ形）
type SpellEffect struct {
	DrawCards    *SpellDrawCards
	GainMagic    *SpellGainMagic
	MultipleDice *SpellMultipleDice
	FixedDice    *SpellFixedDice
	Damage       *SpellDamage
}

type SpellDrawCards struct {
	Count int
}

type SpellGainMagic struct {
	PerLap int
}

type SpellMultipleDice struct {
	Count int
	Turns int
}

type SpellFixedDice struct {
	Value int
	Turns int
}

type SpellDamage struct {
	Amount int
}

// 変えた後の効果の全体を受け取り、どの種類も無ければ効果なしにする。値が下限より小さいのは input.Errors
// （項目は effect.drawCards.count・effect.gainMagic.perLap・effect.multipleDice.count・effect.multipleDice.turns・
// effect.fixedDice.value・effect.fixedDice.turns・effect.damage.amount）。種類が 2 つ以上あるのはコードの誤り（presentation 層が 1 つだけを渡す）
func (c *CardHandler) ChangeSpellEffect(ctx context.Context, id uuid.UUID, revision int64, value SpellEffect) (ChangedCard, error) {
	spellEffect, err := newSpellEffect(value)
	if err != nil {
		return ChangedCard{}, err
	}
	return c.change(ctx, id, revision, func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error) {
		return card.DecideCardChangeSpellEffect(state, card.CardChangeSpellEffectCommand{Effect: spellEffect, ChangedByOperatorID: operatorID}, now)
	})
}

type changeDecideFunc func(state card.CardState, operatorID operator.ID, now time.Time) ([]domain.Event, error)

// 読んでから保存するまでの間にほかの操作が書いていれば、保存がカードのタグの版の衝突で断る。やり直さず ErrRevisionConflict にする
// （やり直すと、画面が見ていない変更の上に黙って書くため）
func (c *CardHandler) change(ctx context.Context, publicID uuid.UUID, revision int64, decide changeDecideFunc) (ChangedCard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedCard{}, ErrNotOperator
	}
	current, err := c.load(ctx, publicID, revision)
	if err != nil {
		return ChangedCard{}, err
	}
	events, err := decide(current, operatorID, c.now())
	if err != nil {
		return ChangedCard{}, changeError(err)
	}
	if len(events) == 0 {
		return ChangedCard{ID: publicID, Revision: revision}, nil
	}
	saved, err := c.store.Save(ctx, current.GetVersions(), events)
	if errors.Is(err, domain.ErrConflict) {
		return ChangedCard{}, ErrRevisionConflict
	}
	if err != nil {
		return ChangedCard{}, err
	}
	next, err := card.EvolveCard(current, saved)
	if err != nil {
		return ChangedCard{}, err
	}
	return ChangedCard{ID: publicID, Revision: next.(card.Card).Position}, nil
}

// 公開 ID でカードを読み、画面が見ていた revision（カードのタグの最後のイベントの位置）と比べる。
// 変わらない操作でも、revision が古ければ ErrRevisionConflict（画面が古い内容を見ていることを知らせるため）
func (c *CardHandler) load(ctx context.Context, publicID uuid.UUID, revision int64) (card.Card, error) {
	cardID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return card.Card{}, ErrCardNotFound
	}
	if err != nil {
		return card.Card{}, err
	}
	loaded, err := c.store.Load(ctx, card.CardTag(cardID))
	if err != nil {
		return card.Card{}, err
	}
	state, err := card.EvolveCard(card.CardInitialState(cardID), loaded)
	if err != nil {
		return card.Card{}, err
	}
	current, ok := state.(card.Card)
	if !ok {
		return card.Card{}, ErrCardNotFound
	}
	if current.Position != revision {
		return card.Card{}, ErrRevisionConflict
	}
	return current, nil
}

func changeError(err error) error {
	switch {
	case errors.Is(err, card.ErrNotCreature), errors.Is(err, card.ErrNotItem), errors.Is(err, card.ErrNotSpell):
		return ErrCardNotFound
	case errors.Is(err, card.ErrInvalidStatusTransition):
		return ErrInvalidCardStatusTransition
	case errors.Is(err, card.ErrNotDraft):
		return ErrCardNotDraft
	case errors.Is(err, card.ErrSpellEffectRequired):
		return ErrSpellEffectRequired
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

func newSpellEffect(source SpellEffect) (effect.SpellEffect, error) {
	switch {
	case source.DrawCards != nil:
		count, err := effect.NewDrawCount(source.DrawCards.Count)
		if err != nil {
			return effect.SpellEffect{}, input.Errors{&input.TooSmall{Field: "effect.drawCards.count", Min: 1}}
		}
		return effect.NewDrawCardsSpellEffect(count), nil
	case source.GainMagic != nil:
		perLap, err := effect.NewMagicPerLap(source.GainMagic.PerLap)
		if err != nil {
			return effect.SpellEffect{}, input.Errors{&input.TooSmall{Field: "effect.gainMagic.perLap", Min: 1}}
		}
		return effect.NewGainMagicSpellEffect(perLap), nil
	case source.MultipleDice != nil:
		invalid := input.Errors{}
		count, countErr := effect.NewDiceCount(source.MultipleDice.Count)
		if countErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.multipleDice.count", Min: 2})
		}
		turns, turnsErr := effect.NewEffectTurns(source.MultipleDice.Turns)
		if turnsErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.multipleDice.turns", Min: 1})
		}
		if len(invalid) > 0 {
			return effect.SpellEffect{}, invalid
		}
		return effect.NewMultipleDiceSpellEffect(count, turns), nil
	case source.FixedDice != nil:
		invalid := input.Errors{}
		value, valueErr := effect.NewDiceFace(source.FixedDice.Value)
		if valueErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.fixedDice.value", Min: 1})
		}
		turns, turnsErr := effect.NewEffectTurns(source.FixedDice.Turns)
		if turnsErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.fixedDice.turns", Min: 1})
		}
		if len(invalid) > 0 {
			return effect.SpellEffect{}, invalid
		}
		return effect.NewFixedDiceSpellEffect(value, turns), nil
	case source.Damage != nil:
		amount, err := effect.NewDamageAmount(source.Damage.Amount)
		if err != nil {
			return effect.SpellEffect{}, input.Errors{&input.TooSmall{Field: "effect.damage.amount", Min: 1}}
		}
		return effect.NewDamageSpellEffect(amount), nil
	default:
		return effect.NoSpellEffect(), nil
	}
}

func spellEffectOf(value effect.SpellEffect) SpellEffect {
	converted := SpellEffect{}
	switch {
	case value.DrawCards != nil:
		converted.DrawCards = &SpellDrawCards{Count: value.DrawCards.Count.Int()}
	case value.GainMagic != nil:
		converted.GainMagic = &SpellGainMagic{PerLap: value.GainMagic.PerLap.Int()}
	case value.MultipleDice != nil:
		converted.MultipleDice = &SpellMultipleDice{Count: value.MultipleDice.Count.Int(), Turns: value.MultipleDice.Turns.Int()}
	case value.FixedDice != nil:
		converted.FixedDice = &SpellFixedDice{Value: value.FixedDice.Value.Int(), Turns: value.FixedDice.Turns.Int()}
	case value.Damage != nil:
		converted.Damage = &SpellDamage{Amount: value.Damage.Amount.Int()}
	}
	return converted
}
