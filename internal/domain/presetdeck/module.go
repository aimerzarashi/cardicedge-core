package presetdeck

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			specTagType, lifecycleTagType, availabilityTagType, publicationTagType,
			nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodePresetDeckRegisteredEvent},
			{Name: cardCountsChangedEventName, Decode: decodePresetDeckCardCountsChangedEvent},
			{Name: publishedEventName, Decode: decodePresetDeckPublishedEvent},
			{Name: availabilityChangedEventName, Decode: decodePresetDeckAvailabilityChangedEvent},
			{Name: deletedEventName, Decode: decodePresetDeckDeletedEvent},
			{Name: nameChangedEventName, Decode: decodePresetDeckNameChangedEvent},
		},
	}
}
