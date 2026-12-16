package card

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// カードのイベントは、変える面のタグを付ける。登録は性能とライフサイクルの状態の両方（CardSpecTag・CardLifecycleTag）、
// 公開・使用不可はライフサイクルの状態だけ、性能の変更は性能だけ。名前は名簿の事実（CardNameRegisteredEvent）なので持たない。
// カードの ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// 登録は種類ごとに分け（初めの性能の形が違うため）、状態・コスト・希少度は種類を問わない 1 つにする（決まりが 3 種類で同じため）
type CardEvent interface {
	domain.Event
	isCardEvent()
}

// 性能は登録の直後の値を明示して持つ（既定の値を変えても、過去のカードの意味が変わらないため）
type CardCreatureRegisteredEvent struct {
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

func (*CardCreatureRegisteredEvent) isCardEvent() {}

func (e *CardCreatureRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID), CardLifecycleTag(e.CardID)}
}

func (*CardCreatureRegisteredEvent) EventType() domain.EventName {
	return cardCreatureRegisteredEventName
}

func (*CardCreatureRegisteredEvent) SchemaVersion() int {
	return 1
}

var cardCreatureRegisteredEventName = domain.NewEventName("CardCreatureRegisteredEvent")

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeCardCreatureRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCreatureRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardItemRegisteredEvent struct {
	domain.EventMeta
	CardID                 ID
	PublicID               uuid.UUID
	Cost                   Cost
	Rarity                 Rarity
	Category               ItemCategory
	Effects                effect.Effects
	RegisteredByOperatorID operator.ID
}

func (*CardItemRegisteredEvent) isCardEvent() {}

func (e *CardItemRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID), CardLifecycleTag(e.CardID)}
}

func (*CardItemRegisteredEvent) EventType() domain.EventName {
	return cardItemRegisteredEventName
}

func (*CardItemRegisteredEvent) SchemaVersion() int {
	return 1
}

var cardItemRegisteredEventName = domain.NewEventName("CardItemRegisteredEvent")

func decodeCardItemRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardItemRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardSpellRegisteredEvent struct {
	domain.EventMeta
	CardID                 ID
	PublicID               uuid.UUID
	Cost                   Cost
	Rarity                 Rarity
	Effect                 effect.SpellEffect
	RegisteredByOperatorID operator.ID
}

func (*CardSpellRegisteredEvent) isCardEvent() {}

func (e *CardSpellRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID), CardLifecycleTag(e.CardID)}
}

func (*CardSpellRegisteredEvent) EventType() domain.EventName {
	return cardSpellRegisteredEventName
}

func (*CardSpellRegisteredEvent) SchemaVersion() int {
	return 1
}

var cardSpellRegisteredEventName = domain.NewEventName("CardSpellRegisteredEvent")

func decodeCardSpellRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardSpellRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 準備中・使用不可から公開中にした
type CardPublishedEvent struct {
	domain.EventMeta
	CardID                ID
	PublishedByOperatorID operator.ID
}

func (*CardPublishedEvent) isCardEvent() {}

func (e *CardPublishedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardLifecycleTag(e.CardID)}
}

func (*CardPublishedEvent) EventType() domain.EventName {
	return cardPublishedEventName
}

func (*CardPublishedEvent) SchemaVersion() int {
	return 1
}

var cardPublishedEventName = domain.NewEventName("CardPublishedEvent")

func decodeCardPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開中から使用不可にした
type CardRetiredEvent struct {
	domain.EventMeta
	CardID              ID
	RetiredByOperatorID operator.ID
}

func (*CardRetiredEvent) isCardEvent() {}

func (e *CardRetiredEvent) Tags() []domain.Tag {
	return []domain.Tag{CardLifecycleTag(e.CardID)}
}

func (*CardRetiredEvent) EventType() domain.EventName {
	return cardRetiredEventName
}

func (*CardRetiredEvent) SchemaVersion() int {
	return 1
}

var cardRetiredEventName = domain.NewEventName("CardRetiredEvent")

func decodeCardRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の値を持つ（ほかの変更のイベントも同じ）
type CardCostChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Cost                Cost
	ChangedByOperatorID operator.ID
}

func (*CardCostChangedEvent) isCardEvent() {}

func (e *CardCostChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardCostChangedEvent) EventType() domain.EventName {
	return cardCostChangedEventName
}

func (*CardCostChangedEvent) SchemaVersion() int {
	return 1
}

var cardCostChangedEventName = domain.NewEventName("CardCostChangedEvent")

func decodeCardCostChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCostChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardRarityChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Rarity              Rarity
	ChangedByOperatorID operator.ID
}

func (*CardRarityChangedEvent) isCardEvent() {}

func (e *CardRarityChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardRarityChangedEvent) EventType() domain.EventName {
	return cardRarityChangedEventName
}

func (*CardRarityChangedEvent) SchemaVersion() int {
	return 1
}

var cardRarityChangedEventName = domain.NewEventName("CardRarityChangedEvent")

func decodeCardRarityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardRarityChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardCreatureElementsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Elements            CreatureElements
	ChangedByOperatorID operator.ID
}

func (*CardCreatureElementsChangedEvent) isCardEvent() {}

func (e *CardCreatureElementsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardCreatureElementsChangedEvent) EventType() domain.EventName {
	return cardCreatureElementsChangedEventName
}

func (*CardCreatureElementsChangedEvent) SchemaVersion() int {
	return 1
}

var cardCreatureElementsChangedEventName = domain.NewEventName("CardCreatureElementsChangedEvent")

func decodeCardCreatureElementsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCreatureElementsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 片方だけ変わるときも両方を持つ（画面で 2 つを並べて直す 1 つの操作のため）
type CardCreatureStatsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Attack              Attack
	HitPoints           HitPoints
	ChangedByOperatorID operator.ID
}

func (*CardCreatureStatsChangedEvent) isCardEvent() {}

func (e *CardCreatureStatsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardCreatureStatsChangedEvent) EventType() domain.EventName {
	return cardCreatureStatsChangedEventName
}

func (*CardCreatureStatsChangedEvent) SchemaVersion() int {
	return 1
}

var cardCreatureStatsChangedEventName = domain.NewEventName("CardCreatureStatsChangedEvent")

func decodeCardCreatureStatsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCreatureStatsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardCreatureItemRestrictionsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	ItemRestrictions    ItemRestrictions
	ChangedByOperatorID operator.ID
}

func (*CardCreatureItemRestrictionsChangedEvent) isCardEvent() {}

func (e *CardCreatureItemRestrictionsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardCreatureItemRestrictionsChangedEvent) EventType() domain.EventName {
	return cardCreatureItemRestrictionsChangedEventName
}

func (*CardCreatureItemRestrictionsChangedEvent) SchemaVersion() int {
	return 1
}

var cardCreatureItemRestrictionsChangedEventName = domain.NewEventName("CardCreatureItemRestrictionsChangedEvent")

func decodeCardCreatureItemRestrictionsChangedEvent(
	meta domain.EventMeta, _ int, payload []byte,
) (domain.Event, error) {
	event := &CardCreatureItemRestrictionsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardCreaturePlacementRestrictionsChangedEvent struct {
	domain.EventMeta
	CardID                ID
	PlacementRestrictions PlacementRestrictions
	ChangedByOperatorID   operator.ID
}

func (*CardCreaturePlacementRestrictionsChangedEvent) isCardEvent() {}

func (e *CardCreaturePlacementRestrictionsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardCreaturePlacementRestrictionsChangedEvent) EventType() domain.EventName {
	return cardCreaturePlacementRestrictionsChangedEventName
}

func (*CardCreaturePlacementRestrictionsChangedEvent) SchemaVersion() int {
	return 1
}

var cardCreaturePlacementRestrictionsChangedEventName = domain.NewEventName(
	"CardCreaturePlacementRestrictionsChangedEvent",
)

func decodeCardCreaturePlacementRestrictionsChangedEvent(
	meta domain.EventMeta, _ int, payload []byte,
) (domain.Event, error) {
	event := &CardCreaturePlacementRestrictionsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardCreatureEffectsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

func (*CardCreatureEffectsChangedEvent) isCardEvent() {}

func (e *CardCreatureEffectsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardCreatureEffectsChangedEvent) EventType() domain.EventName {
	return cardCreatureEffectsChangedEventName
}

func (*CardCreatureEffectsChangedEvent) SchemaVersion() int {
	return 1
}

var cardCreatureEffectsChangedEventName = domain.NewEventName("CardCreatureEffectsChangedEvent")

func decodeCardCreatureEffectsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardCreatureEffectsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardItemCategoryChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Category            ItemCategory
	ChangedByOperatorID operator.ID
}

func (*CardItemCategoryChangedEvent) isCardEvent() {}

func (e *CardItemCategoryChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardItemCategoryChangedEvent) EventType() domain.EventName {
	return cardItemCategoryChangedEventName
}

func (*CardItemCategoryChangedEvent) SchemaVersion() int {
	return 1
}

var cardItemCategoryChangedEventName = domain.NewEventName("CardItemCategoryChangedEvent")

func decodeCardItemCategoryChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardItemCategoryChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardItemEffectsChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Effects             effect.Effects
	ChangedByOperatorID operator.ID
}

func (*CardItemEffectsChangedEvent) isCardEvent() {}

func (e *CardItemEffectsChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardItemEffectsChangedEvent) EventType() domain.EventName {
	return cardItemEffectsChangedEventName
}

func (*CardItemEffectsChangedEvent) SchemaVersion() int {
	return 1
}

var cardItemEffectsChangedEventName = domain.NewEventName("CardItemEffectsChangedEvent")

func decodeCardItemEffectsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardItemEffectsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type CardSpellEffectChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Effect              effect.SpellEffect
	ChangedByOperatorID operator.ID
}

func (*CardSpellEffectChangedEvent) isCardEvent() {}

func (e *CardSpellEffectChangedEvent) Tags() []domain.Tag {
	return []domain.Tag{CardSpecTag(e.CardID)}
}

func (*CardSpellEffectChangedEvent) EventType() domain.EventName {
	return cardSpellEffectChangedEventName
}

func (*CardSpellEffectChangedEvent) SchemaVersion() int {
	return 1
}

var cardSpellEffectChangedEventName = domain.NewEventName("CardSpellEffectChangedEvent")

func decodeCardSpellEffectChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardSpellEffectChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名前の名簿に、この名前をこのカードが使うと載せた事実。種類（クリーチャー・アイテム・スペル）によらない 1 つの名簿
type CardNameRegisteredEvent struct {
	domain.EventMeta
	Name   Name
	CardID ID
}

func (*CardNameRegisteredEvent) isCardEvent() {}

// カードのタグを付けないのは、カードの判断が名前を使わず、名簿の操作とカードの操作を衝突させないため
func (e *CardNameRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{CardNameTag(e.Name), CardNameOwnerTag(e.CardID)}
}

func (*CardNameRegisteredEvent) EventType() domain.EventName {
	return cardNameRegisteredEventName
}

func (*CardNameRegisteredEvent) SchemaVersion() int {
	return 1
}

var cardNameRegisteredEventName = domain.NewEventName("CardNameRegisteredEvent")

func decodeCardNameRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardNameRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このカードの名前を変えた事実。前の名前は手放され、ほかのカードが使える。
// 前の名前を持つのは、手放したことを前の名前のタグにも残すため（後でその名前を登録する操作は、前の名前のタグだけを読む）
type CardNameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	CardID              ID
	ChangedByOperatorID operator.ID
}

func (*CardNameChangedEvent) isCardEvent() {}

// カードのタグを付けない理由は CardNameRegisteredEvent と同じ（性能の変更と衝突させない）。
// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *CardNameChangedEvent) Tags() []domain.Tag {
	previous, next := CardNameTag(e.PreviousName), CardNameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, CardNameOwnerTag(e.CardID)}
	}
	return []domain.Tag{previous, next, CardNameOwnerTag(e.CardID)}
}

func (*CardNameChangedEvent) EventType() domain.EventName {
	return cardNameChangedEventName
}

func (*CardNameChangedEvent) SchemaVersion() int {
	return 1
}

var cardNameChangedEventName = domain.NewEventName("CardNameChangedEvent")

func decodeCardNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CardNameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
