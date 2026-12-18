package npcdeck

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes:    []domain.TagType{specTagType, lifecycleTagType, nameTagType, nameOwnerTagType},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeNPCDeckRegisteredEvent},
			{Name: cardCountsChangedEventName, Decode: decodeNPCDeckCardCountsChangedEvent},
			{Name: publishedEventName, Decode: decodeNPCDeckPublishedEvent},
			{Name: retiredEventName, Decode: decodeNPCDeckRetiredEvent},
			{Name: deletedEventName, Decode: decodeNPCDeckDeletedEvent},
			{Name: nameRegisteredEventName, Decode: decodeNPCDeckNameRegisteredEvent},
			{Name: nameChangedEventName, Decode: decodeNPCDeckNameChangedEvent},
		},
	}
}
