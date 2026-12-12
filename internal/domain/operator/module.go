package operator

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// モジュールの種別の宣言。リソースをまたぐモジュール全体のものなので、リソース名を付けたファイルに置かない
func Types() domain.ModuleTypes {
	return domain.ModuleTypes{
		EntityTypes: []domain.EntityType{entityType},
		TagTypes: []domain.TagType{
			operatorLifecycleTagType, operatorEmailTagType, operatorAccountTagType,
		},
		EventTypes: []domain.EventTypeDef{
			{Name: operatorRegisteredEventName, Decode: decodeOperatorRegisteredEvent},
			{Name: operatorEmailRegisteredEventName, Decode: decodeOperatorEmailRegisteredEvent},
			{Name: operatorAccountLinkedEventName, Decode: decodeOperatorAccountLinkedEvent},
		},
	}
}
