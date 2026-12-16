package grantdeck

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			specTagType, lifecycleTagType, nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeGrantDeckRegisteredEvent},
			{Name: cardCountsChangedEventName, Decode: decodeGrantDeckCardCountsChangedEvent},
			{Name: publishedEventName, Decode: decodeGrantDeckPublishedEvent},
			{Name: retiredEventName, Decode: decodeGrantDeckRetiredEvent},
			{Name: deletedEventName, Decode: decodeGrantDeckDeletedEvent},
			{Name: nameRegisteredEventName, Decode: decodeGrantDeckNameRegisteredEvent},
			{Name: nameChangedEventName, Decode: decodeGrantDeckNameChangedEvent},
		},
	}
}
