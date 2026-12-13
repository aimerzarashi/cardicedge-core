package npcavatar

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			npcAvatarDecksSpecTagType, npcAvatarMindsetsSpecTagType, npcAvatarLifecycleTagType,
			npcAvatarNameTagType, npcAvatarNameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: npcAvatarRegisteredEventName, Decode: decodeNPCAvatarRegisteredEvent},
			{Name: npcAvatarDecksUnassignedEventName, Decode: decodeNPCAvatarDecksUnassignedEvent},
			{Name: npcAvatarDecksAssignedEventName, Decode: decodeNPCAvatarDecksAssignedEvent},
			{Name: npcAvatarMindsetsUnassignedEventName, Decode: decodeNPCAvatarMindsetsUnassignedEvent},
			{Name: npcAvatarMindsetsAssignedEventName, Decode: decodeNPCAvatarMindsetsAssignedEvent},
			{Name: npcAvatarPublishedEventName, Decode: decodeNPCAvatarPublishedEvent},
			{Name: npcAvatarRetiredEventName, Decode: decodeNPCAvatarRetiredEvent},
			{Name: npcAvatarDeletedEventName, Decode: decodeNPCAvatarDeletedEvent},
			{Name: npcAvatarNameRegisteredEventName, Decode: decodeNPCAvatarNameRegisteredEvent},
			{Name: npcAvatarNameChangedEventName, Decode: decodeNPCAvatarNameChangedEvent},
		},
	}
}
