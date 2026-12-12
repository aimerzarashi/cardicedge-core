package studiorule

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes:    []domain.TagType{studioRuleLifecycleTagType, studioRuleBoardSpecTagType, studioRuleNameTagType},
		EventTypes: []domain.EventTypeDef{
			{Name: studioRuleRegisteredEventName, Decode: decodeStudioRuleRegisteredEvent},
			{Name: studioRuleNameRegisteredEventName, Decode: decodeStudioRuleNameRegisteredEvent},
			{Name: studioRuleBoardSpecChangedEventName, Decode: decodeStudioRuleBoardSpecChangedEvent},
		},
	}
}
