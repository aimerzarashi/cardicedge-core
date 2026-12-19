package board

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			layoutSpecTagType, defaultRulesSpecTagType, lifecycleTagType, availabilityTagType, publicationTagType,
			nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeBoardRegisteredEvent},
			{Name: layoutChangedEventName, Decode: decodeBoardLayoutChangedEvent},
			{Name: defaultRulesChangedEventName, Decode: decodeBoardDefaultRulesChangedEvent},
			{Name: publishedEventName, Decode: decodeBoardPublishedEvent},
			{Name: availabilityChangedEventName, Decode: decodeBoardAvailabilityChangedEvent},
			{Name: deletedEventName, Decode: decodeBoardDeletedEvent},
			{Name: nameChangedEventName, Decode: decodeBoardNameChangedEvent},
		},
	}
}
