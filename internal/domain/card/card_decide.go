package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// 変わらない操作（公開中にもう一度公開する・同じ値に変える等）は、イベントを作らない（版を進めず、画面の revision を古くしないため）

func DecideCardRegisterCreature(state CardState, cmd CardRegisterCreatureCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredCard)
	if !ok {
		return nil, ErrInvalidCardState
	}
	event := &CardCreatureRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 s.ID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Elements:               DefaultCreatureElements(),
		Attack:                 DefaultAttack,
		HitPoints:              DefaultHitPoints,
		ItemRestrictions:       DefaultItemRestrictions(),
		PlacementRestrictions:  DefaultPlacementRestrictions(),
		Effects:                effect.DefaultEffects(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardRegisterItem(state CardState, cmd CardRegisterItemCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredCard)
	if !ok {
		return nil, ErrInvalidCardState
	}
	event := &CardItemRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 s.ID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Category:               DefaultItemCategory,
		Effects:                effect.DefaultEffects(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardRegisterSpell(state CardState, cmd CardRegisterSpellCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredCard)
	if !ok {
		return nil, ErrInvalidCardState
	}
	event := &CardSpellRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 s.ID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Effect:                 effect.NoSpellEffect(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 種類を問わない。種類による決まりは、効果の無いスペルを止めることだけ
func DecideCardPublish(state CardState, cmd CardPublishCommand, now time.Time) ([]domain.Event, error) {
	c, ok := state.(Card)
	if !ok {
		return nil, ErrInvalidCardState
	}
	_, changed, err := c.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	// 効果の無いスペルは対戦で使えないため、公開できない（6 種類の効果がそろった core#152 から。2026-11-10 オーナー）
	if spell, ok := c.Spec.(SpellSpec); ok && spell.Effect.IsNone() {
		return nil, ErrSpellEffectRequired
	}
	event := &CardPublishedEvent{EventMeta: domain.NewEventMeta(now), CardID: c.ID, PublishedByOperatorID: cmd.PublishedByOperatorID}
	return []domain.Event{event}, nil
}

func DecideCardRetire(state CardState, cmd CardRetireCommand, now time.Time) ([]domain.Event, error) {
	c, ok := state.(Card)
	if !ok {
		return nil, ErrInvalidCardState
	}
	_, changed, err := c.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &CardRetiredEvent{EventMeta: domain.NewEventMeta(now), CardID: c.ID, RetiredByOperatorID: cmd.RetiredByOperatorID}
	return []domain.Event{event}, nil
}

func DecideCardChangeCost(state CardState, cmd CardChangeCostCommand, now time.Time) ([]domain.Event, error) {
	c, err := editable(state)
	if err != nil || c.Cost == cmd.Cost {
		return nil, err
	}
	event := &CardCostChangedEvent{EventMeta: domain.NewEventMeta(now), CardID: c.ID, Cost: cmd.Cost, ChangedByOperatorID: cmd.ChangedByOperatorID}
	return []domain.Event{event}, nil
}

func DecideCardChangeRarity(state CardState, cmd CardChangeRarityCommand, now time.Time) ([]domain.Event, error) {
	c, err := editable(state)
	if err != nil || c.Rarity == cmd.Rarity {
		return nil, err
	}
	event := &CardRarityChangedEvent{EventMeta: domain.NewEventMeta(now), CardID: c.ID, Rarity: cmd.Rarity, ChangedByOperatorID: cmd.ChangedByOperatorID}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureElements(state CardState, cmd CardChangeCreatureElementsCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableCreature(state)
	if err != nil || spec.Elements.Equal(cmd.Elements) {
		return nil, err
	}
	event := &CardCreatureElementsChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, Elements: cmd.Elements, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureStats(state CardState, cmd CardChangeCreatureStatsCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableCreature(state)
	if err != nil || (spec.Attack == cmd.Attack && spec.HitPoints == cmd.HitPoints) {
		return nil, err
	}
	event := &CardCreatureStatsChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, Attack: cmd.Attack, HitPoints: cmd.HitPoints, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureItemRestrictions(state CardState, cmd CardChangeCreatureItemRestrictionsCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableCreature(state)
	if err != nil || spec.ItemRestrictions.Equal(cmd.ItemRestrictions) {
		return nil, err
	}
	event := &CardCreatureItemRestrictionsChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, ItemRestrictions: cmd.ItemRestrictions, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreaturePlacementRestrictions(state CardState, cmd CardChangeCreaturePlacementRestrictionsCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableCreature(state)
	if err != nil || spec.PlacementRestrictions.Equal(cmd.PlacementRestrictions) {
		return nil, err
	}
	event := &CardCreaturePlacementRestrictionsChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, PlacementRestrictions: cmd.PlacementRestrictions, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureEffects(state CardState, cmd CardChangeCreatureEffectsCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableCreature(state)
	if err != nil || spec.Effects.Equal(cmd.Effects) {
		return nil, err
	}
	if err := checkCreatureEffects(cmd.Effects); err != nil {
		return nil, err
	}
	event := &CardCreatureEffectsChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, Effects: cmd.Effects, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 今の効果を持てない分類には変えられない
func DecideCardChangeItemCategory(state CardState, cmd CardChangeItemCategoryCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableItem(state)
	if err != nil || spec.Category == cmd.Category {
		return nil, err
	}
	if _, found := spec.Effects.NotAllowed(itemAllowedEffectKinds[cmd.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &CardItemCategoryChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, Category: cmd.Category, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeItemEffects(state CardState, cmd CardChangeItemEffectsCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableItem(state)
	if err != nil || spec.Effects.Equal(cmd.Effects) {
		return nil, err
	}
	if _, found := cmd.Effects.NotAllowed(itemAllowedEffectKinds[spec.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &CardItemEffectsChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, Effects: cmd.Effects, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeSpellEffect(state CardState, cmd CardChangeSpellEffectCommand, now time.Time) ([]domain.Event, error) {
	c, spec, err := editableSpell(state)
	if err != nil || spec.Effect.Equal(cmd.Effect) {
		return nil, err
	}
	event := &CardSpellEffectChangedEvent{
		EventMeta: domain.NewEventMeta(now), CardID: c.ID, Effect: cmd.Effect, ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 性能を変えられる（登録済みで準備中の）カード
func editable(state CardState) (Card, error) {
	c, ok := state.(Card)
	if !ok {
		return Card{}, ErrInvalidCardState
	}
	if !c.Status.SpecEditable() {
		return Card{}, ErrNotDraft
	}
	return c, nil
}

// 種類を準備中かより先に確かめる。違う種類のカードは application 層が見つからない扱いにするので、準備中でないことを伝えないため
func editableCreature(state CardState) (Card, CreatureSpec, error) {
	c, ok := state.(Card)
	if !ok {
		return Card{}, CreatureSpec{}, ErrInvalidCardState
	}
	spec, ok := c.Spec.(CreatureSpec)
	if !ok {
		return Card{}, CreatureSpec{}, ErrNotCreature
	}
	if !c.Status.SpecEditable() {
		return Card{}, CreatureSpec{}, ErrNotDraft
	}
	return c, spec, nil
}

func editableItem(state CardState) (Card, ItemSpec, error) {
	c, ok := state.(Card)
	if !ok {
		return Card{}, ItemSpec{}, ErrInvalidCardState
	}
	spec, ok := c.Spec.(ItemSpec)
	if !ok {
		return Card{}, ItemSpec{}, ErrNotItem
	}
	if !c.Status.SpecEditable() {
		return Card{}, ItemSpec{}, ErrNotDraft
	}
	return c, spec, nil
}

func editableSpell(state CardState) (Card, SpellSpec, error) {
	c, ok := state.(Card)
	if !ok {
		return Card{}, SpellSpec{}, ErrInvalidCardState
	}
	spec, ok := c.Spec.(SpellSpec)
	if !ok {
		return Card{}, SpellSpec{}, ErrNotSpell
	}
	if !c.Status.SpecEditable() {
		return Card{}, SpellSpec{}, ErrNotDraft
	}
	return c, spec, nil
}
