package grantdeck

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	grantDeckSpecTagType      = domain.NewTagType("GrantDeckSpecTag")
	grantDeckLifecycleTagType = domain.NewTagType("GrantDeckLifecycleTag")
	grantDeckNameTagType      = domain.NewTagType("GrantDeckNameTag")
	grantDeckNameOwnerTagType = domain.NewTagType("GrantDeckNameOwnerTag")
)

// 配布デッキ 1 つの性能（カードの構成）の判断の境界。ライフサイクルの状態と分ける理由は card.CardSpecTag と同じ
func GrantDeckSpecTag(grantDeckID ID) domain.Tag {
	return domain.NewTag(grantDeckSpecTagType, domain.NewTagValue(strconv.FormatInt(grantDeckID.Int64(), 10)))
}

// 配布デッキ 1 つのライフサイクルの状態（準備中・公開中・使用不可）の判断の境界
func GrantDeckLifecycleTag(grantDeckID ID) domain.Tag {
	return domain.NewTag(grantDeckLifecycleTagType, domain.NewTagValue(strconv.FormatInt(grantDeckID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.CardNameTag と同じ理由）
func GrantDeckNameTag(name Name) domain.Tag {
	return domain.NewTag(grantDeckNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つの配布デッキが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分けるのは、枚数・状態の変更と
// 名前の変更を衝突させず、互いの revision も古くしないため（card.CardNameOwnerTag と同じ）
func GrantDeckNameOwnerTag(grantDeckID ID) domain.Tag {
	return domain.NewTag(grantDeckNameOwnerTagType, domain.NewTagValue(strconv.FormatInt(grantDeckID.Int64(), 10)))
}
