package starterset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			starterSetGrantDecksSpecTagType, starterSetUnlockBoardsSpecTagType, starterSetUnlockNPCAvatarsSpecTagType,
			starterSetLifecycleTagType, starterSetPublicationTagType, starterSetNameTagType, starterSetNameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: starterSetRegisteredEventName, Decode: decodeStarterSetRegisteredEvent},
			{Name: starterSetGrantDecksUnassignedEventName, Decode: decodeStarterSetGrantDecksUnassignedEvent},
			{Name: starterSetGrantDecksAssignedEventName, Decode: decodeStarterSetGrantDecksAssignedEvent},
			{Name: starterSetUnlockBoardsUnassignedEventName, Decode: decodeStarterSetUnlockBoardsUnassignedEvent},
			{Name: starterSetUnlockBoardsAssignedEventName, Decode: decodeStarterSetUnlockBoardsAssignedEvent},
			{Name: starterSetUnlockNPCAvatarsUnassignedEventName, Decode: decodeStarterSetUnlockNPCAvatarsUnassignedEvent},
			{Name: starterSetUnlockNPCAvatarsAssignedEventName, Decode: decodeStarterSetUnlockNPCAvatarsAssignedEvent},
			{Name: starterSetPublishedEventName, Decode: decodeStarterSetPublishedEvent},
			{Name: starterSetRetiredEventName, Decode: decodeStarterSetRetiredEvent},
			{Name: starterSetDeletedEventName, Decode: decodeStarterSetDeletedEvent},
			{Name: starterSetNameRegisteredEventName, Decode: decodeStarterSetNameRegisteredEvent},
			{Name: starterSetNameChangedEventName, Decode: decodeStarterSetNameChangedEvent},
		},
	}
}
