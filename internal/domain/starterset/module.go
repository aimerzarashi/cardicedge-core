package starterset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			unlockPresetDecksSpecTagType, unlockBoardsSpecTagType, unlockNPCAvatarsSpecTagType,
			lifecycleTagType, availabilityTagType, publicationTagType, nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeStarterSetRegisteredEvent},
			{Name: unlockPresetDecksUnassignedEventName, Decode: decodeStarterSetUnlockPresetDecksUnassignedEvent},
			{Name: unlockPresetDecksAssignedEventName, Decode: decodeStarterSetUnlockPresetDecksAssignedEvent},
			{Name: unlockBoardsUnassignedEventName, Decode: decodeStarterSetUnlockBoardsUnassignedEvent},
			{Name: unlockBoardsAssignedEventName, Decode: decodeStarterSetUnlockBoardsAssignedEvent},
			{Name: unlockNPCAvatarsUnassignedEventName, Decode: decodeStarterSetUnlockNPCAvatarsUnassignedEvent},
			{Name: unlockNPCAvatarsAssignedEventName, Decode: decodeStarterSetUnlockNPCAvatarsAssignedEvent},
			{Name: publishedEventName, Decode: decodeStarterSetPublishedEvent},
			{Name: availabilityChangedEventName, Decode: decodeStarterSetAvailabilityChangedEvent},
			{Name: deletedEventName, Decode: decodeStarterSetDeletedEvent},
			{Name: nameChangedEventName, Decode: decodeStarterSetNameChangedEvent},
		},
	}
}
