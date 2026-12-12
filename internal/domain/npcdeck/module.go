package npcdeck

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes:    []domain.TagType{npcDeckSpecTagType, npcDeckLifecycleTagType, npcDeckNameTagType, npcDeckNameOwnerTagType},
		EventTypes: []domain.EventTypeDef{
			{Name: npcDeckRegisteredEventName, Decode: decodeNPCDeckRegisteredEvent},
			{Name: npcDeckCardCountsChangedEventName, Decode: decodeNPCDeckCardCountsChangedEvent},
			{Name: npcDeckPublishedEventName, Decode: decodeNPCDeckPublishedEvent},
			{Name: npcDeckRetiredEventName, Decode: decodeNPCDeckRetiredEvent},
			{Name: npcDeckDeletedEventName, Decode: decodeNPCDeckDeletedEvent},
			{Name: npcDeckNameRegisteredEventName, Decode: decodeNPCDeckNameRegisteredEvent},
			{Name: npcDeckNameChangedEventName, Decode: decodeNPCDeckNameChangedEvent},
		},
	}
}
