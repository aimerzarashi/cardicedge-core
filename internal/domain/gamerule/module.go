package gamerule

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			gameRuleLifecycleTagType, gameRulePlayerSpecTagType, gameRuleMatchSpecTagType, gameRuleNameTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: gameRuleRegisteredEventName, Decode: decodeGameRuleRegisteredEvent},
			{Name: gameRuleNameRegisteredEventName, Decode: decodeGameRuleNameRegisteredEvent},
			{Name: gameRulePlayerSpecChangedEventName, Decode: decodeGameRulePlayerSpecChangedEvent},
			{Name: gameRuleMatchSpecChangedEventName, Decode: decodeGameRuleMatchSpecChangedEvent},
		},
	}
}
