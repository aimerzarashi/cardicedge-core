package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの境界。読むタグを持つ判断はカードには無い（どれも自分のタグに書く）

// 登録の境界。書くタグは、発行した ID の性能・ライフサイクル・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func CardRegisterCreatureBoundary(cardID ID, name Name) domain.Boundary[CardRegisterCreatureState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (CardRegisterCreatureState, error) {
			return EvolveCardRegisterCreature(cardID, name, events)
		},
	)
}

func CardRegisterItemBoundary(cardID ID, name Name) domain.Boundary[CardRegisterItemState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (CardRegisterItemState, error) {
			return EvolveCardRegisterItem(cardID, name, events)
		},
	)
}

func CardRegisterSpellBoundary(cardID ID, name Name) domain.Boundary[CardRegisterSpellState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (CardRegisterSpellState, error) {
			return EvolveCardRegisterSpell(cardID, name, events)
		},
	)
}

func registrationTags(cardID ID, name Name) []domain.Tag {
	return []domain.Tag{
		CardSpecTag(cardID), CardLifecycleTag(cardID), CardNameTag(name), CardNameOwnerTag(cardID),
	}
}

// 公開・使用不可はライフサイクルのタグだけに書く（性能の変更と衝突させず、互いの revision も古くしない。core#223）

func CardPublishBoundary(cardID ID) domain.Boundary[CardPublishState] {
	return lifecycleBoundary(cardID, EvolveCardPublish)
}

func CardRetireBoundary(cardID ID) domain.Boundary[CardRetireState] {
	return lifecycleBoundary(cardID, EvolveCardRetire)
}

// 性能を変える操作は、性能のタグだけに書く

func CardChangeCostBoundary(cardID ID) domain.Boundary[CardChangeCostState] {
	return specBoundary(cardID, EvolveCardChangeCost)
}

func CardChangeRarityBoundary(cardID ID) domain.Boundary[CardChangeRarityState] {
	return specBoundary(cardID, EvolveCardChangeRarity)
}

func CardChangeCreatureElementsBoundary(cardID ID) domain.Boundary[CardChangeCreatureElementsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureElements)
}

func CardChangeCreatureStatsBoundary(cardID ID) domain.Boundary[CardChangeCreatureStatsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureStats)
}

func CardChangeCreatureItemRestrictionsBoundary(cardID ID) domain.Boundary[CardChangeCreatureItemRestrictionsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureItemRestrictions)
}

func CardChangeCreaturePlacementRestrictionsBoundary(
	cardID ID,
) domain.Boundary[CardChangeCreaturePlacementRestrictionsState] {
	return specBoundary(cardID, EvolveCardChangeCreaturePlacementRestrictions)
}

func CardChangeCreatureEffectsBoundary(cardID ID) domain.Boundary[CardChangeCreatureEffectsState] {
	return specBoundary(cardID, EvolveCardChangeCreatureEffects)
}

func CardChangeItemCategoryBoundary(cardID ID) domain.Boundary[CardChangeItemCategoryState] {
	return specBoundary(cardID, EvolveCardChangeItemCategory)
}

func CardChangeItemEffectsBoundary(cardID ID) domain.Boundary[CardChangeItemEffectsState] {
	return specBoundary(cardID, EvolveCardChangeItemEffects)
}

func CardChangeSpellEffectBoundary(cardID ID) domain.Boundary[CardChangeSpellEffectState] {
	return specBoundary(cardID, EvolveCardChangeSpellEffect)
}

func lifecycleBoundary[S any](
	cardID ID, evolve func(ID, []domain.RecordedEvent) (S, error),
) domain.Boundary[S] {
	return domain.NewBoundary(
		[]domain.Tag{CardLifecycleTag(cardID)}, nil,
		func(events []domain.RecordedEvent) (S, error) {
			return evolve(cardID, events)
		},
	)
}

func specBoundary[S any](
	cardID ID, evolve func(ID, []domain.RecordedEvent) (S, error),
) domain.Boundary[S] {
	return domain.NewBoundary(
		[]domain.Tag{CardSpecTag(cardID)}, nil,
		func(events []domain.RecordedEvent) (S, error) {
			return evolve(cardID, events)
		},
	)
}
