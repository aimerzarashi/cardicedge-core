package npcmindset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			actionWeightsSpecTagType, criterionWeightsSpecTagType, lifecycleTagType,
			nameTagType, nameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeNPCMindsetRegisteredEvent},
			{Name: actionWeightsChangedEventName, Decode: decodeNPCMindsetActionWeightsChangedEvent},
			{Name: criterionWeightsChangedEventName, Decode: decodeNPCMindsetCriterionWeightsChangedEvent},
			{Name: publishedEventName, Decode: decodeNPCMindsetPublishedEvent},
			{Name: retiredEventName, Decode: decodeNPCMindsetRetiredEvent},
			{Name: deletedEventName, Decode: decodeNPCMindsetDeletedEvent},
			{Name: nameRegisteredEventName, Decode: decodeNPCMindsetNameRegisteredEvent},
			{Name: nameChangedEventName, Decode: decodeNPCMindsetNameChangedEvent},
		},
	}
}
