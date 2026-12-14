package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
)

// 変わらない操作（公開中にもう一度公開する・同じ値に変える等）は、イベントを作らない（版を進めず、画面の revision を古くしないため）

// 登録は、カードの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// 名簿は種類をまたいで 1 つなので、クリーチャーが使う名前はアイテム・スペルにも使えない
func DecideCardRegisterCreature(
	state CardRegisterCreatureState, cmd CardRegisterCreatureCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &CardCreatureRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 cmd.CardID,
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
	return []domain.Event{event, nameRegistered(cmd.CardID, cmd.Name, now)}, nil
}

func DecideCardRegisterItem(
	state CardRegisterItemState, cmd CardRegisterItemCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &CardItemRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 cmd.CardID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Category:               DefaultItemCategory,
		Effects:                effect.DefaultEffects(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(cmd.CardID, cmd.Name, now)}, nil
}

func DecideCardRegisterSpell(
	state CardRegisterSpellState, cmd CardRegisterSpellCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &CardSpellRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 cmd.CardID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Effect:                 effect.NoSpellEffect(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(cmd.CardID, cmd.Name, now)}, nil
}

func checkRegistration(registered, nameUsed bool) error {
	if registered {
		return ErrInvalidCardState
	}
	if nameUsed {
		return ErrCardNameAlreadyRegistered
	}
	return nil
}

func nameRegistered(cardID ID, name Name, now time.Time) domain.Event {
	return &CardNameRegisteredEvent{
		EventMeta: domain.NewEventMeta(now),
		Name:      name,
		CardID:    cardID,
	}
}

// 公開・使用不可は性能を見ない。効果の無いスペル等が使えるかは、使うもの・選ぶものを決めるときに確かめる
// （ライフサイクルの状態をほかの情報と依存させないため。2026-12-11 オーナー。core#223）
func DecideCardPublish(
	state CardPublishState, cmd CardPublishCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	event := &CardPublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		CardID:                cmd.CardID,
		PublishedByOperatorID: cmd.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardRetire(
	state CardRetireState, cmd CardRetireCommand, now time.Time,
) ([]domain.Event, error) {
	_, changed, err := state.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	event := &CardRetiredEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		RetiredByOperatorID: cmd.RetiredByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 性能はどの状態でも変えられる（公開した後に直せるようにする。core#223）

func DecideCardChangeCost(
	state CardChangeCostState, cmd CardChangeCostCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Cost == cmd.Cost {
		return nil, nil
	}
	event := &CardCostChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Cost:                cmd.Cost,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeRarity(
	state CardChangeRarityState, cmd CardChangeRarityCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Rarity == cmd.Rarity {
		return nil, nil
	}
	event := &CardRarityChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Rarity:              cmd.Rarity,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureElements(
	state CardChangeCreatureElementsState, cmd CardChangeCreatureElementsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Elements.Equal(cmd.Elements) {
		return nil, nil
	}
	event := &CardCreatureElementsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Elements:            cmd.Elements,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureStats(
	state CardChangeCreatureStatsState, cmd CardChangeCreatureStatsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Attack == cmd.Attack && state.HitPoints == cmd.HitPoints {
		return nil, nil
	}
	event := &CardCreatureStatsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Attack:              cmd.Attack,
		HitPoints:           cmd.HitPoints,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureItemRestrictions(
	state CardChangeCreatureItemRestrictionsState, cmd CardChangeCreatureItemRestrictionsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.ItemRestrictions.Equal(cmd.ItemRestrictions) {
		return nil, nil
	}
	event := &CardCreatureItemRestrictionsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		ItemRestrictions:    cmd.ItemRestrictions,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreaturePlacementRestrictions(
	state CardChangeCreaturePlacementRestrictionsState,
	cmd CardChangeCreaturePlacementRestrictionsCommand,
	now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.PlacementRestrictions.Equal(cmd.PlacementRestrictions) {
		return nil, nil
	}
	event := &CardCreaturePlacementRestrictionsChangedEvent{
		EventMeta:             domain.NewEventMeta(now),
		CardID:                cmd.CardID,
		PlacementRestrictions: cmd.PlacementRestrictions,
		ChangedByOperatorID:   cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeCreatureEffects(
	state CardChangeCreatureEffectsState, cmd CardChangeCreatureEffectsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Creature {
		return nil, ErrNotCreature
	}
	if state.Effects.Equal(cmd.Effects) {
		return nil, nil
	}
	if err := checkCreatureEffects(cmd.Effects); err != nil {
		return nil, err
	}
	event := &CardCreatureEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effects:             cmd.Effects,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

// 今の効果を持てない分類には変えられない
func DecideCardChangeItemCategory(
	state CardChangeItemCategoryState, cmd CardChangeItemCategoryCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Item {
		return nil, ErrNotItem
	}
	if state.Category == cmd.Category {
		return nil, nil
	}
	if _, found := state.Effects.NotAllowed(itemAllowedEffectKinds[cmd.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &CardItemCategoryChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Category:            cmd.Category,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeItemEffects(
	state CardChangeItemEffectsState, cmd CardChangeItemEffectsCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Item {
		return nil, ErrNotItem
	}
	if state.Effects.Equal(cmd.Effects) {
		return nil, nil
	}
	if _, found := cmd.Effects.NotAllowed(itemAllowedEffectKinds[state.Category]); found {
		return nil, ErrItemEffectNotAllowed
	}
	event := &CardItemEffectsChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effects:             cmd.Effects,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}

func DecideCardChangeSpellEffect(
	state CardChangeSpellEffectState, cmd CardChangeSpellEffectCommand, now time.Time,
) ([]domain.Event, error) {
	if !state.Spell {
		return nil, ErrNotSpell
	}
	if state.Effect.Equal(cmd.Effect) {
		return nil, nil
	}
	event := &CardSpellEffectChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		CardID:              cmd.CardID,
		Effect:              cmd.Effect,
		ChangedByOperatorID: cmd.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
