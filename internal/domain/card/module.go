package card

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes:    []domain.TagType{specTagType, lifecycleTagType, nameTagType, nameOwnerTagType},
		EventTypes: []domain.EventTypeDef{
			{Name: creatureRegisteredEventName, Decode: decodeCardCreatureRegisteredEvent},
			{Name: itemRegisteredEventName, Decode: decodeCardItemRegisteredEvent},
			{Name: spellRegisteredEventName, Decode: decodeCardSpellRegisteredEvent},
			{Name: publishedEventName, Decode: decodeCardPublishedEvent},
			{Name: retiredEventName, Decode: decodeCardRetiredEvent},
			{Name: costChangedEventName, Decode: decodeCardCostChangedEvent},
			{Name: rarityChangedEventName, Decode: decodeCardRarityChangedEvent},
			{Name: creatureElementsChangedEventName, Decode: decodeCardCreatureElementsChangedEvent},
			{Name: creatureStatsChangedEventName, Decode: decodeCardCreatureStatsChangedEvent},
			{
				Name:   creatureItemRestrictionsChangedEventName,
				Decode: decodeCardCreatureItemRestrictionsChangedEvent,
			},
			{
				Name:   creaturePlacementRestrictionsChangedEventName,
				Decode: decodeCardCreaturePlacementRestrictionsChangedEvent,
			},
			{Name: creatureEffectsChangedEventName, Decode: decodeCardCreatureEffectsChangedEvent},
			{Name: itemCategoryChangedEventName, Decode: decodeCardItemCategoryChangedEvent},
			{Name: itemEffectsChangedEventName, Decode: decodeCardItemEffectsChangedEvent},
			{Name: spellEffectChangedEventName, Decode: decodeCardSpellEffectChangedEvent},
			{Name: nameRegisteredEventName, Decode: decodeCardNameRegisteredEvent},
			{Name: nameChangedEventName, Decode: decodeCardNameChangedEvent},
		},
	}
}
