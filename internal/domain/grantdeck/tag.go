package grantdeck

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	specTagType      = domain.NewTagType("GrantDeckSpecTag")
	lifecycleTagType = domain.NewTagType("GrantDeckLifecycleTag")
	nameTagType      = domain.NewTagType("GrantDeckNameTag")
	nameOwnerTagType = domain.NewTagType("GrantDeckNameOwnerTag")
)

// 配布デッキ 1 つの性能（カードの構成）の判断の境界。ライフサイクルの状態と分ける理由は card.SpecTag と同じ
func SpecTag(grantDeckID ID) domain.Tag {
	return domain.NewTag(specTagType, domain.NewTagValue(strconv.FormatInt(grantDeckID.Int64(), 10)))
}

// 配布デッキ 1 つのライフサイクルの状態（準備中・公開中・使用不可）の判断の境界
func LifecycleTag(grantDeckID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, domain.NewTagValue(strconv.FormatInt(grantDeckID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.NameTag と同じ理由）
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つの配布デッキが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分けるのは、枚数・状態の変更と
// 名前の変更を衝突させず、互いの revision も古くしないため（card.NameOwnerTag と同じ）
func NameOwnerTag(grantDeckID ID) domain.Tag {
	return domain.NewTag(nameOwnerTagType, domain.NewTagValue(strconv.FormatInt(grantDeckID.Int64(), 10)))
}
