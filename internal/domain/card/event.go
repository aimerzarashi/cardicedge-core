package card

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	creatureRegisteredEventName          = domain.NewEventName("CardCreatureRegisteredEvent")
	itemRegisteredEventName              = domain.NewEventName("CardItemRegisteredEvent")
	spellRegisteredEventName             = domain.NewEventName("CardSpellRegisteredEvent")
	creaturePublishedEventName           = domain.NewEventName("CardCreaturePublishedEvent")
	itemPublishedEventName               = domain.NewEventName("CardItemPublishedEvent")
	spellPublishedEventName              = domain.NewEventName("CardSpellPublishedEvent")
	availabilityChangedEventName         = domain.NewEventName("CardAvailabilityChangedEvent")
	costChangedEventName                 = domain.NewEventName("CardCostChangedEvent")
	rarityChangedEventName               = domain.NewEventName("CardRarityChangedEvent")
	creatureElementsChangedEventName     = domain.NewEventName("CardCreatureElementsChangedEvent")
	creatureStatsChangedEventName        = domain.NewEventName("CardCreatureStatsChangedEvent")
	creatureRestrictionsChangedEventName = domain.NewEventName("CardCreatureRestrictionsChangedEvent")
	creatureEffectsChangedEventName      = domain.NewEventName("CardCreatureEffectsChangedEvent")
	itemCategoryChangedEventName         = domain.NewEventName("CardItemCategoryChangedEvent")
	itemEffectsChangedEventName          = domain.NewEventName("CardItemEffectsChangedEvent")
	spellEffectChangedEventName          = domain.NewEventName("CardSpellEffectChangedEvent")
	nameChangedEventName                 = domain.NewEventName("CardNameChangedEvent")
)

// カードのイベントは、変える面のタグを付ける。登録はすべての面（SpecTag・LifecycleTag）と名簿のタグ、
// 使用可否の変更は使用可否だけ、公開は公開のタグだけ、性能の変更は性能だけ、名前の変更は名簿のタグだけ。
// カードの ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// 登録は種類ごとに分け（初めの性能の形が違うため）、状態・コスト・希少度は種類を問わない 1 つにする（決まりが 3 種類で同じため）
type Event interface {
	domain.Event
	isCardEvent()
}

// 性能は登録の直後の値を明示して持つ（既定の値を変えても、過去のカードの意味が変わらないため）。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230。アイテム・スペルも同じ）。名簿は種類によらない 1 つ
type CreatureRegisteredEvent struct {
	domain.EventMeta
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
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
	return []domain.Tag{
		SpecTag(e.CardID),
		LifecycleTag(e.CardID),
		AvailabilityTag(e.CardID),
		NameTag(e.Name),
		NameOwnerTag(e.CardID),
	}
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
	Name                   Name
	Cost                   Cost
	Rarity                 Rarity
	Category               ItemCategory
	Effects                effect.Effects
	RegisteredByOperatorID operator.ID
}

func (*ItemRegisteredEvent) isCardEvent() {}

func (e *ItemRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		SpecTag(e.CardID),
		LifecycleTag(e.CardID),
		AvailabilityTag(e.CardID),
		NameTag(e.Name),
		NameOwnerTag(e.CardID),
	}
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
	Name                   Name
	Cost                   Cost
	Rarity                 Rarity
	Effect                 effect.SpellEffect
	RegisteredByOperatorID operator.ID
}

func (*SpellRegisteredEvent) isCardEvent() {}

func (e *SpellRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		SpecTag(e.CardID),
		LifecycleTag(e.CardID),
		AvailabilityTag(e.CardID),
		NameTag(e.Name),
		NameOwnerTag(e.CardID),
	}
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

// 公開した時点の姿をまるごと持つ（Snapshot）。公開するたびに出し、game に渡すものはこのイベントだけから作る（core#231）。
// 参照先は ID だけを持ち、参照先の中身は参照先の公開のイベントから読む。
// 種類ごとに分けるのは、1 つにまとめるとその種類に無い項目が空になるため
type CreaturePublishedEvent struct {
	domain.EventMeta
	CardID                ID
	Name                  Name
	Availability          master.Availability
	Cost                  Cost
	Rarity                Rarity
	Elements              CreatureElements
	Attack                Attack
	HitPoints             HitPoints
	ItemRestrictions      ItemRestrictions
	PlacementRestrictions PlacementRestrictions
	Effects               effect.Effects
	PublishedByOperatorID operator.ID
}

func (*CreaturePublishedEvent) isCardEvent() {}

func (e *CreaturePublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.CardID)}
}

func (*CreaturePublishedEvent) EventType() domain.EventName {
	return creaturePublishedEventName
}

func (*CreaturePublishedEvent) SchemaVersion() int {
	return 1
}

func decodeCardCreaturePublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CreaturePublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type ItemPublishedEvent struct {
	domain.EventMeta
	CardID                ID
	Name                  Name
	Availability          master.Availability
	Cost                  Cost
	Rarity                Rarity
	Category              ItemCategory
	Effects               effect.Effects
	PublishedByOperatorID operator.ID
}

func (*ItemPublishedEvent) isCardEvent() {}

func (e *ItemPublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.CardID)}
}

func (*ItemPublishedEvent) EventType() domain.EventName {
	return itemPublishedEventName
}

func (*ItemPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeCardItemPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &ItemPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type SpellPublishedEvent struct {
	domain.EventMeta
	CardID                ID
	Name                  Name
	Availability          master.Availability
	Cost                  Cost
	Rarity                Rarity
	Effect                effect.SpellEffect
	PublishedByOperatorID operator.ID
}

func (*SpellPublishedEvent) isCardEvent() {}

func (e *SpellPublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.CardID)}
}

func (*SpellPublishedEvent) EventType() domain.EventName {
	return spellPublishedEventName
}

func (*SpellPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeCardSpellPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &SpellPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の使用可否を持つ。使用不可と使用可でイベントを分けないのは、持つ項目が同じで、値を変えるほかのイベントとそろうため（core#231）
type AvailabilityChangedEvent struct {
	domain.EventMeta
	CardID              ID
	Availability        master.Availability
	ChangedByOperatorID operator.ID
}

func (*AvailabilityChangedEvent) isCardEvent() {}

func (e *AvailabilityChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{AvailabilityTag(e.CardID)}
}

func (*AvailabilityChangedEvent) EventType() domain.EventName {
	return availabilityChangedEventName
}

func (*AvailabilityChangedEvent) SchemaVersion() int {
	return 1
}

func decodeCardAvailabilityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &AvailabilityChangedEvent{EventMeta: meta}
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

// カードのタグを付けないのは、名簿の操作と性能の変更を衝突させないため。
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
