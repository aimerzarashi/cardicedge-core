package board

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			boardLayoutSpecTagType, boardDefaultRulesSpecTagType, boardLifecycleTagType, boardNameTagType, boardNameOwnerTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: boardRegisteredEventName, Decode: decodeBoardRegisteredEvent},
			{Name: boardLayoutChangedEventName, Decode: decodeBoardLayoutChangedEvent},
			{Name: boardDefaultRulesChangedEventName, Decode: decodeBoardDefaultRulesChangedEvent},
			{Name: boardPublishedEventName, Decode: decodeBoardPublishedEvent},
			{Name: boardRetiredEventName, Decode: decodeBoardRetiredEvent},
			{Name: boardDeletedEventName, Decode: decodeBoardDeletedEvent},
			{Name: boardNameRegisteredEventName, Decode: decodeBoardNameRegisteredEvent},
			{Name: boardNameChangedEventName, Decode: decodeBoardNameChangedEvent},
		},
	}
}
