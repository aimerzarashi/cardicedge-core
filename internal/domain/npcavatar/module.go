package npcavatar

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			decksSpecTagType, mindsetsSpecTagType, lifecycleTagType, availabilityTagType, publicationTagType,
			nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeNPCAvatarRegisteredEvent},
			{Name: decksUnassignedEventName, Decode: decodeNPCAvatarDecksUnassignedEvent},
			{Name: decksAssignedEventName, Decode: decodeNPCAvatarDecksAssignedEvent},
			{Name: mindsetsUnassignedEventName, Decode: decodeNPCAvatarMindsetsUnassignedEvent},
			{Name: mindsetsAssignedEventName, Decode: decodeNPCAvatarMindsetsAssignedEvent},
			{Name: publishedEventName, Decode: decodeNPCAvatarPublishedEvent},
			{Name: availabilityChangedEventName, Decode: decodeNPCAvatarAvailabilityChangedEvent},
			{Name: deletedEventName, Decode: decodeNPCAvatarDeletedEvent},
			{Name: nameChangedEventName, Decode: decodeNPCAvatarNameChangedEvent},
		},
	}
}
