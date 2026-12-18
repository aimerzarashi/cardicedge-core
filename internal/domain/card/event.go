package card

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	creatureRegisteredEventName          = domain.NewEventName("CardCreatureRegisteredEvent")
	itemRegisteredEventName              = domain.NewEventName("CardItemRegisteredEvent")
	spellRegisteredEventName             = domain.NewEventName("CardSpellRegisteredEvent")
	publishedEventName                   = domain.NewEventName("CardPublishedEvent")
	retiredEventName                     = domain.NewEventName("CardRetiredEvent")
	costChangedEventName                 = domain.NewEventName("CardCostChangedEvent")
	rarityChangedEventName               = domain.NewEventName("CardRarityChangedEvent")
	creatureElementsChangedEventName     = domain.NewEventName("CardCreatureElementsChangedEvent")
	creatureStatsChangedEventName        = domain.NewEventName("CardCreatureStatsChangedEvent")
	creatureRestrictionsChangedEventName = domain.NewEventName("CardCreatureRestrictionsChangedEvent")
	creatureEffectsChangedEventName      = domain.NewEventName("CardCreatureEffectsChangedEvent")
	itemCategoryChangedEventName         = domain.NewEventName("CardItemCategoryChangedEvent")
	itemEffectsChangedEventName          = domain.NewEventName("CardItemEffectsChangedEvent")
	spellEffectChangedEventName          = domain.NewEventName("CardSpellEffectChangedEvent")
	nameRegisteredEventName              = domain.NewEventName("CardNameRegisteredEvent")
	nameChangedEventName                 = domain.NewEventName("CardNameChangedEvent")
)

// カードのイベントは、変える面のタグを付ける。登録は性能とライフサイクルの状態の両方（SpecTag・LifecycleTag）、
// 公開・使用不可はライフサイクルの状態だけ、性能の変更は性能だけ。名前は名簿の事実（NameRegisteredEvent）なので持たない。
// カードの ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// 登録は種類ごとに分け（初めの性能の形が違うため）、状態・コスト・希少度は種類を問わない 1 つにする（決まりが 3 種類で同じため）
type Event interface {
	domain.Event
	isCardEvent()
}

// 性能は登録の直後の値を明示して持つ（既定の値を変えても、過去のカードの意味が変わらないため）
type CreatureRegisteredEvent struct {
	domain.EventMeta
	CardID                 ID
	PublicID               uuid.UUID
	Cost                   Cost
	Rarity                 Rarity
	Elements               CreatureElements
	Attack                 Attack
	HitPoints              HitPoints
	ItemRestrictions       ItemRestrictions
	PlacementRestrictions  PlacementRestrictions
	Effects                effect.Effects
	RegisteredByOperatorID operator.ID
}

func (*CreatureRegisteredEvent) isCardEvent() {}

func (e *CreatureRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID), LifecycleTag(e.CardID)}
}

func (*CreatureRegisteredEvent) EventType() domain.EventName {
	return creatureRegisteredEventName
}

func (*CreatureRegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeCardCreatureRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CreatureRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type ItemRegisteredEvent struct {
	domain.EventMeta
	CardID                 ID
	PublicID               uuid.UUID
	Cost                   Cost
	Rarity                 Rarity
	Category               ItemCategory
	Effects                effect.Effects
	RegisteredByOperatorID operator.ID
}

func (*ItemRegisteredEvent) isCardEvent() {}

func (e *ItemRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID), LifecycleTag(e.CardID)}
}

func (*ItemRegisteredEvent) EventType() domain.EventName {
	return itemRegisteredEventName
}

func (*ItemRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeCardItemRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &ItemRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type SpellRegisteredEvent struct {
	domain.EventMeta
	CardID                 ID
	PublicID               uuid.UUID
	Cost                   Cost
	Rarity                 Rarity
	Effect                 effect.SpellEffect
	RegisteredByOperatorID operator.ID
}

func (*SpellRegisteredEvent) isCardEvent() {}

func (e *SpellRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID), LifecycleTag(e.CardID)}
}

func (*SpellRegisteredEvent) EventType() domain.EventName {
	return spellRegisteredEventName
}

func (*SpellRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeCardSpellRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &SpellRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 準備中・使用不可から公開中にした
type PublishedEvent struct {
	domain.EventMeta
	CardID                ID
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isCardEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.CardID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodeCardPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開中から使用不可にした
type RetiredEvent struct {
	domain.EventMeta
	CardID              ID
	RetiredByOperatorID operator.ID
}

func (*RetiredEvent) isCardEvent() {}

func (e *RetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(e.CardID)}
}

func (*RetiredEvent) EventType() domain.EventName {
	return retiredEventName
}

func (*RetiredEvent) SchemaVersion() int {
	return 1
}

func decodeCardRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の値を持つ（ほかの変更のイベントも同じ）
type CostChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Cost                Cost
	ChangedByOperatorID operator.ID
}

func (*CostChangedEvent) isCardEvent() {}

func (e *CostChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*CostChangedEvent) EventType() domain.EventName {
	return costChangedEventName
}

func (*CostChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardCostChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CostChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type RarityChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Rarity              Rarity
	ChangedByOperatorID operator.ID
}

func (*RarityChangedEvent) isCardEvent() {}

func (e *RarityChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*RarityChangedEvent) EventType() domain.EventName {
	return rarityChangedEventName
}

func (*RarityChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardRarityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RarityChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CreatureElementsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Elements            CreatureElements
	ChangedByOperatorID operator.ID
}

func (*CreatureElementsChangedEvent) isCardEvent() {}

func (e *CreatureElementsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*CreatureElementsChangedEvent) EventType() domain.EventName {
	return creatureElementsChangedEventName
}

func (*CreatureElementsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardCreatureElementsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CreatureElementsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 片方だけ変わるときも両方を持つ（画面で 2 つを並べて直す 1 つの操作のため）
type CreatureStatsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Attack              Attack
	HitPoints           HitPoints
	ChangedByOperatorID operator.ID
}

func (*CreatureStatsChangedEvent) isCardEvent() {}

func (e *CreatureStatsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*CreatureStatsChangedEvent) EventType() domain.EventName {
	return creatureStatsChangedEventName
}

func (*CreatureStatsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardCreatureStatsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CreatureStatsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// アイテム制限と配置制限は、どちらも変えた後の全体を持つ（画面が 1 つの操作で両方を決めるため。片方だけ変えても両方を残す。
// 2026-12-18 オーナー。core#229）
type CreatureRestrictionsChangedEvent struct {
	domain.EventMeta
	CardID                ID
	ItemRestrictions      ItemRestrictions
	PlacementRestrictions PlacementRestrictions
	ChangedByOperatorID   operator.ID
}

func (*CreatureRestrictionsChangedEvent) isCardEvent() {}

func (e *CreatureRestrictionsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*CreatureRestrictionsChangedEvent) EventType() domain.EventName {
	return creatureRestrictionsChangedEventName
}

func (*CreatureRestrictionsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardCreatureRestrictionsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CreatureRestrictionsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CreatureEffectsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

func (*CreatureEffectsChangedEvent) isCardEvent() {}

func (e *CreatureEffectsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*CreatureEffectsChangedEvent) EventType() domain.EventName {
	return creatureEffectsChangedEventName
}

func (*CreatureEffectsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardCreatureEffectsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CreatureEffectsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type ItemCategoryChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Category            ItemCategory
	ChangedByOperatorID operator.ID
}

func (*ItemCategoryChangedEvent) isCardEvent() {}

func (e *ItemCategoryChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*ItemCategoryChangedEvent) EventType() domain.EventName {
	return itemCategoryChangedEventName
}

func (*ItemCategoryChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardItemCategoryChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &ItemCategoryChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type ItemEffectsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

func (*ItemEffectsChangedEvent) isCardEvent() {}

func (e *ItemEffectsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*ItemEffectsChangedEvent) EventType() domain.EventName {
	return itemEffectsChangedEventName
}

func (*ItemEffectsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardItemEffectsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &ItemEffectsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type SpellEffectChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Effect              effect.SpellEffect
	ChangedByOperatorID operator.ID
}

func (*SpellEffectChangedEvent) isCardEvent() {}

func (e *SpellEffectChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{SpecTag(e.CardID)}
}

func (*SpellEffectChangedEvent) EventType() domain.EventName {
	return spellEffectChangedEventName
}

func (*SpellEffectChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardSpellEffectChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &SpellEffectChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこのカードが使うと載せた事実。種類（クリーチャー・アイテム・スペル）によらない 1 つの名簿
type NameRegisteredEvent struct {
	domain.EventMeta
	Name   Name
	CardID ID
}

func (*NameRegisteredEvent) isCardEvent() {}

// カードのタグを付けないのは、カードの判断が名前を使わず、名簿の操作とカードの操作を衝突させないため
func (e *NameRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{NameTag(e.Name), NameOwnerTag(e.CardID)}
}

func (*NameRegisteredEvent) EventType() domain.EventName {
	return nameRegisteredEventName
}

func (*NameRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeCardNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このカードの名前を変えた事実。前の名前は手放され、ほかのカードが使える。
// 前の名前を持つのは、手放したことを前の名前のタグにも残すため（後でその名前を登録する操作は、前の名前のタグだけを読む）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	CardID              ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isCardEvent() {}

// カードのタグを付けない理由は NameRegisteredEvent と同じ（性能の変更と衝突させない）。
// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.CardID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.CardID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
