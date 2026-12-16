package card

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes:    []domain.TagType{cardSpecTagType, cardLifecycleTagType, cardNameTagType, cardNameOwnerTagType},
		EventTypes: []domain.EventTypeDef{
			{Name: cardCreatureRegisteredEventName, Decode: decodeCardCreatureRegisteredEvent},
			{Name: cardItemRegisteredEventName, Decode: decodeCardItemRegisteredEvent},
			{Name: cardSpellRegisteredEventName, Decode: decodeCardSpellRegisteredEvent},
			{Name: cardPublishedEventName, Decode: decodeCardPublishedEvent},
			{Name: cardRetiredEventName, Decode: decodeCardRetiredEvent},
			{Name: cardCostChangedEventName, Decode: decodeCardCostChangedEvent},
			{Name: cardRarityChangedEventName, Decode: decodeCardRarityChangedEvent},
			{Name: cardCreatureElementsChangedEventName, Decode: decodeCardCreatureElementsChangedEvent},
			{Name: cardCreatureStatsChangedEventName, Decode: decodeCardCreatureStatsChangedEvent},
			{
				Name:   cardCreatureItemRestrictionsChangedEventName,
				Decode: decodeCardCreatureItemRestrictionsChangedEvent,
			},
			{
				Name:   cardCreaturePlacementRestrictionsChangedEventName,
				Decode: decodeCardCreaturePlacementRestrictionsChangedEvent,
			},
			{Name: cardCreatureEffectsChangedEventName, Decode: decodeCardCreatureEffectsChangedEvent},
			{Name: cardItemCategoryChangedEventName, Decode: decodeCardItemCategoryChangedEvent},
			{Name: cardItemEffectsChangedEventName, Decode: decodeCardItemEffectsChangedEvent},
			{Name: cardSpellEffectChangedEventName, Decode: decodeCardSpellEffectChangedEvent},
			{Name: cardNameRegisteredEventName, Decode: decodeCardNameRegisteredEvent},
			{Name: cardNameChangedEventName, Decode: decodeCardNameChangedEvent},
		},
	}
}
