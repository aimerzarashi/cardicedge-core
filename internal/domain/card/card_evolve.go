package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの Evolve は、境界で読んだイベントから、下の小さな部品で今の性能・状態を組み立て、判断に要る値だけを State に写す

func EvolveCardRegisterCreature(
	cardID ID, name Name, events []domain.RecordedEvent,
) (CardRegisterCreatureState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return CardRegisterCreatureState{Registered: registered, NameUsed: nameUsed}, err
}

func EvolveCardRegisterItem(cardID ID, name Name, events []domain.RecordedEvent) (CardRegisterItemState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return CardRegisterItemState{Registered: registered, NameUsed: nameUsed}, err
}

func EvolveCardRegisterSpell(cardID ID, name Name, events []domain.RecordedEvent) (CardRegisterSpellState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return CardRegisterSpellState{Registered: registered, NameUsed: nameUsed}, err
}

// 発行した ID のカードがもう登録されているか、名前をほかのカードが使っているか
func evolveRegistration(cardID ID, name Name, events []domain.RecordedEvent) (bool, bool, error) {
	_, exists, specErr := evolveSpec(cardID, events)
	if specErr != nil {
		return false, false, specErr
	}
	roster, rosterErr := evolveNameRoster(cardID, name, events)
	if rosterErr != nil {
		return false, false, rosterErr
	}
	return exists, roster.used, nil
}

func EvolveCardPublish(cardID ID, events []domain.RecordedEvent) (CardPublishState, error) {
	status, err := existingStatus(cardID, events)
	return CardPublishState{Status: status}, err
}

func EvolveCardRetire(cardID ID, events []domain.RecordedEvent) (CardRetireState, error) {
	status, err := existingStatus(cardID, events)
	return CardRetireState{Status: status}, err
}

func EvolveCardChangeCost(cardID ID, events []domain.RecordedEvent) (CardChangeCostState, error) {
	current, err := existingSpec(cardID, events)
	return CardChangeCostState{Cost: current.cost}, err
}

func EvolveCardChangeRarity(cardID ID, events []domain.RecordedEvent) (CardChangeRarityState, error) {
	current, err := existingSpec(cardID, events)
	return CardChangeRarityState{Rarity: current.rarity}, err
}

func EvolveCardChangeCreatureElements(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureElementsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureElementsState{Creature: creature, Elements: spec.Elements}, err
}

func EvolveCardChangeCreatureStats(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureStatsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureStatsState{Creature: creature, Attack: spec.Attack, HitPoints: spec.HitPoints}, err
}

func EvolveCardChangeCreatureItemRestrictions(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureItemRestrictionsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureItemRestrictionsState{
		Creature:         creature,
		ItemRestrictions: spec.ItemRestrictions,
	}, err
}

func EvolveCardChangeCreaturePlacementRestrictions(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreaturePlacementRestrictionsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreaturePlacementRestrictionsState{
		Creature:              creature,
		PlacementRestrictions: spec.PlacementRestrictions,
	}, err
}

func EvolveCardChangeCreatureEffects(
	cardID ID, events []domain.RecordedEvent,
) (CardChangeCreatureEffectsState, error) {
	spec, creature, err := existingCreature(cardID, events)
	return CardChangeCreatureEffectsState{Creature: creature, Effects: spec.Effects}, err
}

func EvolveCardChangeItemCategory(cardID ID, events []domain.RecordedEvent) (CardChangeItemCategoryState, error) {
	spec, item, err := existingItem(cardID, events)
	return CardChangeItemCategoryState{Item: item, Category: spec.Category, Effects: spec.Effects}, err
}

func EvolveCardChangeItemEffects(cardID ID, events []domain.RecordedEvent) (CardChangeItemEffectsState, error) {
	spec, item, err := existingItem(cardID, events)
	return CardChangeItemEffectsState{Item: item, Category: spec.Category, Effects: spec.Effects}, err
}

func EvolveCardChangeSpellEffect(cardID ID, events []domain.RecordedEvent) (CardChangeSpellEffectState, error) {
	current, err := existingSpec(cardID, events)
	if err != nil {
		return CardChangeSpellEffectState{}, err
	}
	spec, spell := current.spec.(SpellSpec)
	return CardChangeSpellEffectState{Spell: spell, Effect: spec.Effect}, nil
}

// ライフサイクルの状態。ほかのリソースの Evolve も、カードが使えるかを読むのに使う（配布デッキに新しく入れるカード等）。
// 登録されていなければ exists が false
func EvolveCardLifecycleStatus(cardID ID, events []domain.RecordedEvent) (Status, bool, error) {
	var status Status
	exists := false
	tag := CardLifecycleTag(cardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *CardCreatureRegisteredEvent, *CardItemRegisteredEvent, *CardSpellRegisteredEvent:
			if exists {
				return "", false, ErrInvalidCardState
			}
			status, exists = StatusDraft, true
		case *CardPublishedEvent:
			if !exists {
				return "", false, ErrInvalidCardState
			}
			next, _, err := status.Publish()
			if err != nil {
				return "", false, err
			}
			status = next
		case *CardRetiredEvent:
			if !exists {
				return "", false, ErrInvalidCardState
			}
			next, _, err := status.Retire()
			if err != nil {
				return "", false, err
			}
			status = next
		default:
			return "", false, ErrInvalidCardState
		}
	}
	return status, exists, nil
}

func existingStatus(cardID ID, events []domain.RecordedEvent) (Status, error) {
	status, exists, err := EvolveCardLifecycleStatus(cardID, events)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", ErrCardNotFound
	}
	return status, nil
}

// 今の性能（3 種類に共通の値と、種類ごとの性能）
type currentSpec struct {
	cost   Cost
	rarity Rarity
	spec   Spec
}

func existingSpec(cardID ID, events []domain.RecordedEvent) (currentSpec, error) {
	current, exists, err := evolveSpec(cardID, events)
	if err != nil {
		return currentSpec{}, err
	}
	if !exists {
		return currentSpec{}, ErrCardNotFound
	}
	return current, nil
}

func existingCreature(cardID ID, events []domain.RecordedEvent) (CreatureSpec, bool, error) {
	current, err := existingSpec(cardID, events)
	if err != nil {
		return CreatureSpec{}, false, err
	}
	spec, ok := current.spec.(CreatureSpec)
	return spec, ok, nil
}

func existingItem(cardID ID, events []domain.RecordedEvent) (ItemSpec, bool, error) {
	current, err := existingSpec(cardID, events)
	if err != nil {
		return ItemSpec{}, false, err
	}
	spec, ok := current.spec.(ItemSpec)
	return spec, ok, nil
}

// 性能のタグを持つイベントを順に当てる。種類だけのイベントが違う種類のカードに付くのは、壊れた記録なので ErrInvalidCardState にする
func evolveSpec(cardID ID, events []domain.RecordedEvent) (currentSpec, bool, error) {
	tag := CardSpecTag(cardID)
	var current currentSpec
	exists := false
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if registered, ok := registeredSpec(recorded.Event); ok {
			if exists {
				return currentSpec{}, false, ErrInvalidCardState
			}
			current, exists = registered, true
			continue
		}
		if !exists {
			return currentSpec{}, false, ErrInvalidCardState
		}
		next, err := changedSpec(current, recorded.Event)
		if err != nil {
			return currentSpec{}, false, err
		}
		current = next
	}
	return current, exists, nil
}

func registeredSpec(event domain.Event) (currentSpec, bool) {
	switch e := event.(type) {
	case *CardCreatureRegisteredEvent:
		return currentSpec{cost: e.Cost, rarity: e.Rarity, spec: CreatureSpec{
			Elements:              e.Elements,
			Attack:                e.Attack,
			HitPoints:             e.HitPoints,
			ItemRestrictions:      e.ItemRestrictions,
			PlacementRestrictions: e.PlacementRestrictions,
			Effects:               e.Effects,
		}}, true
	case *CardItemRegisteredEvent:
		return currentSpec{
			cost:   e.Cost,
			rarity: e.Rarity,
			spec:   ItemSpec{Category: e.Category, Effects: e.Effects},
		}, true
	case *CardSpellRegisteredEvent:
		return currentSpec{cost: e.Cost, rarity: e.Rarity, spec: SpellSpec{Effect: e.Effect}}, true
	default:
		return currentSpec{}, false
	}
}

func changedSpec(current currentSpec, event domain.Event) (currentSpec, error) {
	switch e := event.(type) {
	case *CardCostChangedEvent:
		current.cost = e.Cost
		return current, nil
	case *CardRarityChangedEvent:
		current.rarity = e.Rarity
		return current, nil
	case *CardCreatureElementsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.Elements = e.Elements
			return spec
		})
	case *CardCreatureStatsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.Attack = e.Attack
			spec.HitPoints = e.HitPoints
			return spec
		})
	case *CardCreatureItemRestrictionsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.ItemRestrictions = e.ItemRestrictions
			return spec
		})
	case *CardCreaturePlacementRestrictionsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.PlacementRestrictions = e.PlacementRestrictions
			return spec
		})
	case *CardCreatureEffectsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.Effects = e.Effects
			return spec
		})
	case *CardItemCategoryChangedEvent:
		return withItemSpec(current, func(spec ItemSpec) ItemSpec {
			spec.Category = e.Category
			return spec
		})
	case *CardItemEffectsChangedEvent:
		return withItemSpec(current, func(spec ItemSpec) ItemSpec {
			spec.Effects = e.Effects
			return spec
		})
	case *CardSpellEffectChangedEvent:
		if _, ok := current.spec.(SpellSpec); !ok {
			return currentSpec{}, ErrInvalidCardState
		}
		current.spec = SpellSpec{Effect: e.Effect}
		return current, nil
	default:
		return currentSpec{}, ErrInvalidCardState
	}
}

func withCreatureSpec(current currentSpec, change func(CreatureSpec) CreatureSpec) (currentSpec, error) {
	spec, ok := current.spec.(CreatureSpec)
	if !ok {
		return currentSpec{}, ErrInvalidCardState
	}
	current.spec = change(spec)
	return current, nil
}

func withItemSpec(current currentSpec, change func(ItemSpec) ItemSpec) (currentSpec, error) {
	spec, ok := current.spec.(ItemSpec)
	if !ok {
		return currentSpec{}, ErrInvalidCardState
	}
	current.spec = change(spec)
	return current, nil
}
