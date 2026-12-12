package readmodel

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// cards.card_type の値。並び順を表す。素の数にしないのは、件数などほかの数と取り違えてもコンパイルが通らないように
type CardType int16

const (
	CardTypeCreature CardType = 1
	CardTypeItem     CardType = 2
	CardTypeSpell    CardType = 3
)

// DB の cards.card_type など、外から来た数を種類にする
func NewCardType(value int16) (CardType, error) {
	cardType := CardType(value)
	if cardType < CardTypeCreature || cardType > CardTypeSpell {
		return 0, fmt.Errorf("readmodel: unknown card type: %d", value)
	}
	return cardType, nil
}

// cards.status の値。domain の card.Status を使わないのは、read model の型を presentation 層に見せるため、ドメインの型への依存を持ち込まないように
type CardStatus string

const (
	CardStatusDraft     CardStatus = "draft"
	CardStatusPublished CardStatus = "published"
	CardStatusRetired   CardStatus = "retired"
)

// DB の cards.status など、外から来た値を状態にする
func NewCardStatus(value string) (CardStatus, error) {
	status := CardStatus(value)
	switch status {
	case CardStatusDraft, CardStatusPublished, CardStatusRetired:
		return status, nil
	default:
		return "", fmt.Errorf("readmodel: unknown card status: %q", value)
	}
}

// cards の 1 行。個別の列（CardType・Status・SortName）は並べ替え・絞り込み用、Metadata は表示用。
// 種類は列だけに持つ（並べ替えに必ず要り、読み出しで毎回取るため。表示用にも持つと、同じ事実が 2 か所になる）。
// 状態は絞り込みに使う列と、表示に使う metadata の両方に持つ
type Card struct {
	CardID   uuid.UUID
	CardType CardType
	Status   CardStatus
	SortName string
	Metadata CardMetadata
	// イベントはオペレーターを内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	RegisteredBy operator.ID
	UpdatedBy    operator.ID
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）
type CardMetadata struct {
	ID     uuid.UUID  `json:"id"`
	Name   string     `json:"name"`
	Status CardStatus `json:"status"`
	// 3 種類に共通の性能。game には make publish-master がこの JSON をそのまま写し、デッキ・手札の表示と、対戦を始めるときの
	// 性能の写しの元になる（studio と game の約束。core#112）。希少度は domain の card.Rarity の値（normal・strange・rare・extra）
	Cost   int    `json:"cost"`
	Rarity string `json:"rarity"`
	// 種類ごとの性能は、種類の名前の入れ子に置く（フラットに並べると種類をまたいで名前がぶつかり、どの種類の値か読み取れないため。
	// 2026-11-07 オーナー）。ほかの種類の分は持たず、省く
	Creature *CreatureMetadata `json:"creature,omitempty"`
	Item     *ItemMetadata     `json:"item,omitempty"`
	Spell    *SpellMetadata    `json:"spell,omitempty"`
	// 画面が変える操作に渡す値。カードのタグか、そのカードの名前の名簿のイベントの最後の位置（domain_events.id）。
	// 名前の変更のコマンドは名前の名簿を、ほかのコマンドはカードのタグを読んで比べるので、どちらでも進める（core#223）
	Revision     int64     `json:"revision"`
	RegisteredAt time.Time `json:"registered_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	// 投影では空のまま。書くときに repository が RegisteredBy・UpdatedBy から公開 ID を入れる
	RegisteredBy uuid.UUID `json:"registered_by"`
	UpdatedBy    uuid.UUID `json:"updated_by"`
}

// クリーチャーだけの性能。属性は domain の element.Creature の値（fire・earth・water・wind・neutral）を火・地・水・風の順に並べた配列
type CreatureMetadata struct {
	Elements              []string         `json:"elements"`
	Attack                int              `json:"attack"`
	HitPoints             int              `json:"hit_points"`
	ItemRestrictions      []string         `json:"item_restrictions"`
	PlacementRestrictions []string         `json:"placement_restrictions"`
	Effects               []EffectMetadata `json:"effects"`
}

// アイテムだけの性能。分類は domain の card.ItemCategory の値（weapon・armor・scroll）、効果は並びの順（core#177）
type ItemMetadata struct {
	Category string           `json:"category"`
	Effects  []EffectMetadata `json:"effects"`
}

// 効果（アイテムとクリーチャーで共有する。core#178）。domain の effect.Effect と同じ形（持っている種類の名前の下に値を置く）
type EffectMetadata struct {
	AttackModifier               *ValueEffectMetadata       `json:"attack_modifier,omitempty"`
	HitPointsModifier            *ValueEffectMetadata       `json:"hit_points_modifier,omitempty"`
	AttackOverride               *RangeEffectMetadata       `json:"attack_override,omitempty"`
	HitPointsOverride            *RangeEffectMetadata       `json:"hit_points_override,omitempty"`
	AttackMultiplier             *PercentEffectMetadata     `json:"attack_multiplier,omitempty"`
	NullifyOpponentTerrainEffect *EmptyEffectMetadata       `json:"nullify_opponent_terrain_effect,omitempty"`
	StrikeFirst                  *EmptyEffectMetadata       `json:"strike_first,omitempty"`
	StrikeLast                   *EmptyEffectMetadata       `json:"strike_last,omitempty"`
	NullifyReceivedDamage        *ConstrainedEffectMetadata `json:"nullify_received_damage,omitempty"`
	TollMultiplier               *PercentEffectMetadata     `json:"toll_multiplier,omitempty"`
	ForbidInvasion               *EmptyEffectMetadata       `json:"forbid_invasion,omitempty"`
	ForbidMovement               *EmptyEffectMetadata       `json:"forbid_movement,omitempty"`
	ReturnToHandOnDestruction    *DestructionEffectMetadata `json:"return_to_hand_on_destruction,omitempty"`
	GainMagicOnDestruction       *DestructionEffectMetadata `json:"gain_magic_on_destruction,omitempty"`
	UseCreatureAsItem            *ElementsEffectMetadata    `json:"use_creature_as_item,omitempty"`
}

// 属性の集合を持つ効果（手札のクリーチャーをアイテムとして使える）。属性はクリーチャーの属性と同じ名前（火・地・水・風・無の順）
type ElementsEffectMetadata struct {
	Elements []string `json:"elements"`
}

// 破壊されたときの効果（発動する破壊と、魔力を得るは額。手札に戻るは額を持たないので省く）。破壊は invading・defending・board
type DestructionEffectMetadata struct {
	Destructions []string `json:"destructions"`
	Amount       int      `json:"amount,omitempty"`
}

// 値を 1 つだけ持つ効果（AT・HP の増減）
type ValueEffectMetadata struct {
	Value int `json:"value"`
}

// 範囲を持つ効果（AT・HP の上書き。固定は最小と最大が同じ）
type RangeEffectMetadata struct {
	Minimum int `json:"minimum"`
	Maximum int `json:"maximum"`
}

// 百分率を持つ効果（AT の倍率は制約も持つ。通行料の倍率は制約を持たないので省く）
type PercentEffectMetadata struct {
	Percent     int                  `json:"percent"`
	Constraints []ConstraintMetadata `json:"constraints,omitempty"`
}

// 制約だけを持つ効果（受けるダメージを 0 にする）
type ConstrainedEffectMetadata struct {
	Constraints []ConstraintMetadata `json:"constraints"`
}

// 値を持たない効果
type EmptyEffectMetadata struct{}

// 効果の制約。domain の effect.Constraint と同じ形
type ConstraintMetadata struct {
	OpponentCreatureElement *OpponentCreatureElementConstraintMetadata `json:"opponent_creature_element,omitempty"`
}

// 属性はクリーチャーの属性と同じ名前（火・地・水・風・無の順）
type OpponentCreatureElementConstraintMetadata struct {
	Elements []string `json:"elements"`
}

func effectsMetadata(effects effect.Effects) []EffectMetadata {
	values := make([]EffectMetadata, len(effects))
	for i, value := range effects {
		switch {
		case value.AttackModifier != nil:
			values[i].AttackModifier = &ValueEffectMetadata{Value: value.AttackModifier.Value.Int()}
		case value.HitPointsModifier != nil:
			values[i].HitPointsModifier = &ValueEffectMetadata{Value: value.HitPointsModifier.Value.Int()}
		case value.AttackOverride != nil:
			values[i].AttackOverride = &RangeEffectMetadata{Minimum: value.AttackOverride.Minimum.Int(), Maximum: value.AttackOverride.Maximum.Int()}
		case value.HitPointsOverride != nil:
			values[i].HitPointsOverride = &RangeEffectMetadata{Minimum: value.HitPointsOverride.Minimum.Int(), Maximum: value.HitPointsOverride.Maximum.Int()}
		case value.AttackMultiplier != nil:
			// AT の倍率は制約が無くても [] で書く（ゲームが項目の欠けと見分けるため）
			values[i].AttackMultiplier = &PercentEffectMetadata{Percent: value.AttackMultiplier.Percent.Int(), Constraints: append([]ConstraintMetadata{}, constraintsMetadata(value.AttackMultiplier.Constraints)...)}
		case value.NullifyOpponentTerrainEffect != nil:
			values[i].NullifyOpponentTerrainEffect = &EmptyEffectMetadata{}
		case value.StrikeFirst != nil:
			values[i].StrikeFirst = &EmptyEffectMetadata{}
		case value.StrikeLast != nil:
			values[i].StrikeLast = &EmptyEffectMetadata{}
		case value.NullifyReceivedDamage != nil:
			values[i].NullifyReceivedDamage = &ConstrainedEffectMetadata{Constraints: constraintsMetadata(value.NullifyReceivedDamage.Constraints)}
		case value.TollMultiplier != nil:
			values[i].TollMultiplier = &PercentEffectMetadata{Percent: value.TollMultiplier.Percent.Int()}
		case value.ForbidInvasion != nil:
			values[i].ForbidInvasion = &EmptyEffectMetadata{}
		case value.ForbidMovement != nil:
			values[i].ForbidMovement = &EmptyEffectMetadata{}
		case value.ReturnToHandOnDestruction != nil:
			values[i].ReturnToHandOnDestruction = &DestructionEffectMetadata{Destructions: destructionsMetadata(value.ReturnToHandOnDestruction.Destructions)}
		case value.GainMagicOnDestruction != nil:
			values[i].GainMagicOnDestruction = &DestructionEffectMetadata{
				Destructions: destructionsMetadata(value.GainMagicOnDestruction.Destructions), Amount: value.GainMagicOnDestruction.Amount.Int(),
			}
		case value.UseCreatureAsItem != nil:
			elements := make([]string, len(value.UseCreatureAsItem.Elements))
			for j, creatureElement := range value.UseCreatureAsItem.Elements {
				elements[j] = creatureElement.String()
			}
			values[i].UseCreatureAsItem = &ElementsEffectMetadata{Elements: elements}
		}
	}
	return values
}

func constraintsMetadata(constraints effect.Constraints) []ConstraintMetadata {
	values := make([]ConstraintMetadata, len(constraints))
	for i, constraint := range constraints {
		elements := make([]string, len(constraint.OpponentCreatureElement.Elements))
		for j, creatureElement := range constraint.OpponentCreatureElement.Elements {
			elements[j] = creatureElement.String()
		}
		values[i].OpponentCreatureElement = &OpponentCreatureElementConstraintMetadata{Elements: elements}
	}
	return values
}

// スペルだけの性能
type SpellMetadata struct {
	Effect SpellEffectMetadata `json:"effect"`
}

// スペルの効果。domain の effect.SpellEffect と同じ形（持っている種類の名前の下に値を入れ、効果なしは {}）。種類ごとの型を分けるのも同じ（2026-11-10 オーナー）
type SpellEffectMetadata struct {
	DrawCards    *SpellDrawCardsMetadata    `json:"draw_cards,omitempty"`
	GainMagic    *SpellGainMagicMetadata    `json:"gain_magic,omitempty"`
	MultipleDice *SpellMultipleDiceMetadata `json:"multiple_dice,omitempty"`
	FixedDice    *SpellFixedDiceMetadata    `json:"fixed_dice,omitempty"`
	Damage       *SpellDamageMetadata       `json:"damage,omitempty"`
}

type SpellDamageMetadata struct {
	Amount int `json:"amount"`
}

type SpellFixedDiceMetadata struct {
	Value int `json:"value"`
	Turns int `json:"turns"`
}

type SpellDrawCardsMetadata struct {
	Count int `json:"count"`
}

type SpellGainMagicMetadata struct {
	PerLap int `json:"per_lap"`
}

type SpellMultipleDiceMetadata struct {
	Count int `json:"count"`
	Turns int `json:"turns"`
}

func spellEffectMetadata(effect effect.SpellEffect) SpellEffectMetadata {
	var metadata SpellEffectMetadata
	if effect.DrawCards != nil {
		metadata.DrawCards = &SpellDrawCardsMetadata{Count: effect.DrawCards.Count.Int()}
	}
	if effect.GainMagic != nil {
		metadata.GainMagic = &SpellGainMagicMetadata{PerLap: effect.GainMagic.PerLap.Int()}
	}
	if effect.MultipleDice != nil {
		metadata.MultipleDice = &SpellMultipleDiceMetadata{Count: effect.MultipleDice.Count.Int(), Turns: effect.MultipleDice.Turns.Int()}
	}
	if effect.FixedDice != nil {
		metadata.FixedDice = &SpellFixedDiceMetadata{Value: effect.FixedDice.Value.Int(), Turns: effect.FixedDice.Turns.Int()}
	}
	if effect.Damage != nil {
		metadata.Damage = &SpellDamageMetadata{Amount: effect.Damage.Amount.Int()}
	}
	return metadata
}

// カードのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る。position はイベントの位置
func (state Card) Evolve(position int64, event domain.Event) Card {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *card.CardCreatureRegisteredEvent:
		state = registeredCard(e.PublicID, CardTypeCreature, e.Cost, e.Rarity, position, occurredAt, e.RegisteredByOperatorID)
		state.Metadata.Creature = &CreatureMetadata{
			Elements: e.Elements.Strings(), Attack: e.Attack.Int(), HitPoints: e.HitPoints.Int(),
			ItemRestrictions: e.ItemRestrictions.Strings(), PlacementRestrictions: e.PlacementRestrictions.Strings(), Effects: effectsMetadata(e.Effects),
		}
	case *card.CardItemRegisteredEvent:
		state = registeredCard(e.PublicID, CardTypeItem, e.Cost, e.Rarity, position, occurredAt, e.RegisteredByOperatorID)
		state.Metadata.Item = &ItemMetadata{Category: e.Category.String(), Effects: effectsMetadata(e.Effects)}
	case *card.CardSpellRegisteredEvent:
		state = registeredCard(e.PublicID, CardTypeSpell, e.Cost, e.Rarity, position, occurredAt, e.RegisteredByOperatorID)
		state.Metadata.Spell = &SpellMetadata{Effect: spellEffectMetadata(e.Effect)}
	case *card.CardNameRegisteredEvent:
		// 名前は登録と同じ保存で書くので、日時も人も登録のものと同じ。revision は進める（名前の変更のコマンドが、
		// このカードの名前のイベントの位置を画面が見た時点と比べるため。進め忘れると、名前を見た画面がいつまでも断られる）
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state.Metadata.Revision = position
	case *card.CardNameChangedEvent:
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardPublishedEvent:
		state = state.changeStatus(CardStatusPublished, position, occurredAt, e.PublishedByOperatorID)
	case *card.CardRetiredEvent:
		state = state.changeStatus(CardStatusRetired, position, occurredAt, e.RetiredByOperatorID)
	case *card.CardCostChangedEvent:
		state.Metadata.Cost = e.Cost.Int()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardRarityChangedEvent:
		state.Metadata.Rarity = e.Rarity.String()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardCreatureElementsChangedEvent:
		changed := *state.Metadata.Creature
		changed.Elements = e.Elements.Strings()
		state.Metadata.Creature = &changed
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardCreatureStatsChangedEvent:
		changed := *state.Metadata.Creature
		changed.Attack = e.Attack.Int()
		changed.HitPoints = e.HitPoints.Int()
		state.Metadata.Creature = &changed
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardCreatureItemRestrictionsChangedEvent:
		changed := *state.Metadata.Creature
		changed.ItemRestrictions = e.ItemRestrictions.Strings()
		state.Metadata.Creature = &changed
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardCreaturePlacementRestrictionsChangedEvent:
		changed := *state.Metadata.Creature
		changed.PlacementRestrictions = e.PlacementRestrictions.Strings()
		state.Metadata.Creature = &changed
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardCreatureEffectsChangedEvent:
		changed := *state.Metadata.Creature
		changed.Effects = effectsMetadata(e.Effects)
		state.Metadata.Creature = &changed
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardItemCategoryChangedEvent:
		changed := *state.Metadata.Item
		changed.Category = e.Category.String()
		state.Metadata.Item = &changed
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardItemEffectsChangedEvent:
		changed := *state.Metadata.Item
		changed.Effects = effectsMetadata(e.Effects)
		state.Metadata.Item = &changed
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *card.CardSpellEffectChangedEvent:
		state.Metadata.Spell = &SpellMetadata{Effect: spellEffectMetadata(e.Effect)}
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	}
	return state
}

// 名前は名簿のイベントで入る（登録のイベントは名前を持たない）
func registeredCard(publicID uuid.UUID, cardType CardType, cost card.Cost, rarity card.Rarity, position int64, occurredAt time.Time, by operator.ID) Card {
	return Card{
		CardID:   publicID,
		CardType: cardType,
		Status:   CardStatusDraft,
		Metadata: CardMetadata{
			ID: publicID, Status: CardStatusDraft, Cost: cost.Int(), Rarity: rarity.String(),
			Revision: position, RegisteredAt: occurredAt, UpdatedAt: occurredAt,
		},
		RegisteredBy: by,
		UpdatedBy:    by,
	}
}

func (state Card) changeStatus(status CardStatus, position int64, occurredAt time.Time, by operator.ID) Card {
	state.Status = status
	state.Metadata.Status = status
	return state.changed(position, occurredAt, by)
}

// 変えた操作の位置・日時・人を残す（状態・性能の変更で共通）
func (state Card) changed(position int64, occurredAt time.Time, by operator.ID) Card {
	state.Metadata.Revision = position
	state.Metadata.UpdatedAt = occurredAt
	state.UpdatedBy = by
	return state
}

func destructionsMetadata(destructions effect.Destructions) []string {
	values := make([]string, len(destructions))
	for i, destruction := range destructions {
		values[i] = string(destruction)
	}
	return values
}
