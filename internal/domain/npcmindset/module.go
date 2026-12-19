package npcmindset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			actionWeightsSpecTagType, criterionWeightsSpecTagType, lifecycleTagType, availabilityTagType, publicationTagType,
			nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeNPCMindsetRegisteredEvent},
			{Name: actionWeightsChangedEventName, Decode: decodeNPCMindsetActionWeightsChangedEvent},
			{Name: criterionWeightsChangedEventName, Decode: decodeNPCMindsetCriterionWeightsChangedEvent},
			{Name: publishedEventName, Decode: decodeNPCMindsetPublishedEvent},
			{Name: availabilityChangedEventName, Decode: decodeNPCMindsetAvailabilityChangedEvent},
			{Name: deletedEventName, Decode: decodeNPCMindsetDeletedEvent},
			{Name: nameChangedEventName, Decode: decodeNPCMindsetNameChangedEvent},
		},
	}
}
