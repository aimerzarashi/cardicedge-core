package npcmindset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			npcMindsetActionWeightsSpecTagType, npcMindsetCriterionWeightsSpecTagType, npcMindsetLifecycleTagType,
			npcMindsetNameTagType, npcMindsetNameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: npcMindsetRegisteredEventName, Decode: decodeNPCMindsetRegisteredEvent},
			{Name: npcMindsetActionWeightsChangedEventName, Decode: decodeNPCMindsetActionWeightsChangedEvent},
			{Name: npcMindsetCriterionWeightsChangedEventName, Decode: decodeNPCMindsetCriterionWeightsChangedEvent},
			{Name: npcMindsetPublishedEventName, Decode: decodeNPCMindsetPublishedEvent},
			{Name: npcMindsetRetiredEventName, Decode: decodeNPCMindsetRetiredEvent},
			{Name: npcMindsetDeletedEventName, Decode: decodeNPCMindsetDeletedEvent},
			{Name: npcMindsetNameRegisteredEventName, Decode: decodeNPCMindsetNameRegisteredEvent},
			{Name: npcMindsetNameChangedEventName, Decode: decodeNPCMindsetNameChangedEvent},
		},
	}
}
