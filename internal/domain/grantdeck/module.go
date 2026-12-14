package grantdeck

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			grantDeckSpecTagType, grantDeckLifecycleTagType, grantDeckNameTagType, grantDeckNameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: grantDeckRegisteredEventName, Decode: decodeGrantDeckRegisteredEvent},
			{Name: grantDeckCardCountsChangedEventName, Decode: decodeGrantDeckCardCountsChangedEvent},
			{Name: grantDeckPublishedEventName, Decode: decodeGrantDeckPublishedEvent},
			{Name: grantDeckRetiredEventName, Decode: decodeGrantDeckRetiredEvent},
			{Name: grantDeckDeletedEventName, Decode: decodeGrantDeckDeletedEvent},
			{Name: grantDeckNameRegisteredEventName, Decode: decodeGrantDeckNameRegisteredEvent},
			{Name: grantDeckNameChangedEventName, Decode: decodeGrantDeckNameChangedEvent},
		},
	}
}
