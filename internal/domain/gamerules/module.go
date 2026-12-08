package gamerules

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes:    []domain.TagType{gameRulesTagType, gameRulesNameTagType},
		EventTypes: []domain.EventTypeDef{
			{Name: gameRulesRegisteredEventName, Decode: decodeGameRulesRegisteredEvent},
			{Name: gameRulesNameRegisteredEventName, Decode: decodeGameRulesNameRegisteredEvent},
		},
	}
}
