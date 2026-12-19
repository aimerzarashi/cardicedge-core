package card

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			specTagType, lifecycleTagType, availabilityTagType, publicationTagType, nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: creatureRegisteredEventName, Decode: decodeCardCreatureRegisteredEvent},
			{Name: itemRegisteredEventName, Decode: decodeCardItemRegisteredEvent},
			{Name: spellRegisteredEventName, Decode: decodeCardSpellRegisteredEvent},
			{Name: creaturePublishedEventName, Decode: decodeCardCreaturePublishedEvent},
			{Name: itemPublishedEventName, Decode: decodeCardItemPublishedEvent},
			{Name: spellPublishedEventName, Decode: decodeCardSpellPublishedEvent},
			{Name: availabilityChangedEventName, Decode: decodeCardAvailabilityChangedEvent},
			{Name: costChangedEventName, Decode: decodeCardCostChangedEvent},
			{Name: rarityChangedEventName, Decode: decodeCardRarityChangedEvent},
			{Name: creatureElementsChangedEventName, Decode: decodeCardCreatureElementsChangedEvent},
			{Name: creatureStatsChangedEventName, Decode: decodeCardCreatureStatsChangedEvent},
			{Name: creatureRestrictionsChangedEventName, Decode: decodeCardCreatureRestrictionsChangedEvent},
			{Name: creatureEffectsChangedEventName, Decode: decodeCardCreatureEffectsChangedEvent},
			{Name: itemCategoryChangedEventName, Decode: decodeCardItemCategoryChangedEvent},
			{Name: itemEffectsChangedEventName, Decode: decodeCardItemEffectsChangedEvent},
			{Name: spellEffectChangedEventName, Decode: decodeCardSpellEffectChangedEvent},
			{Name: nameChangedEventName, Decode: decodeCardNameChangedEvent},
		},
	}
}
