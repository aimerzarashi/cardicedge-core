package studiorule

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes:    []domain.TagType{lifecycleTagType, boardSpecTagType, nameTagType},
		EventTypes: []domain.EventTypeDef{
			{Name: registeredEventName, Decode: decodeStudioRuleRegisteredEvent},
			{Name: nameRegisteredEventName, Decode: decodeStudioRuleNameRegisteredEvent},
			{Name: boardSpecChangedEventName, Decode: decodeStudioRuleBoardSpecChangedEvent},
		},
	}
}
