package npcdeck

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	npcDeckSpecTagType      = domain.NewTagType("NPCDeckSpecTag")
	npcDeckLifecycleTagType = domain.NewTagType("NPCDeckLifecycleTag")
	npcDeckNameTagType      = domain.NewTagType("NPCDeckNameTag")
	npcDeckNameOwnerTagType = domain.NewTagType("NPCDeckNameOwnerTag")
)

// NPC のデッキ 1 つの性能（カードの構成）の判断の境界。ライフサイクルの状態と分ける理由は card.CardSpecTag と同じ
func NPCDeckSpecTag(npcDeckID ID) domain.Tag {
	return domain.NewTag(npcDeckSpecTagType, domain.NewTagValue(strconv.FormatInt(npcDeckID.Int64(), 10)))
}

// NPC のデッキ 1 つのライフサイクルの状態（準備中・公開中・使用不可）の判断の境界
func NPCDeckLifecycleTag(npcDeckID ID) domain.Tag {
	return domain.NewTag(npcDeckLifecycleTagType, domain.NewTagValue(strconv.FormatInt(npcDeckID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.CardNameTag と同じ理由）
func NPCDeckNameTag(name Name) domain.Tag {
	return domain.NewTag(npcDeckNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つのNPC のデッキが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分けるのは、枚数・状態の変更と
// 名前の変更を衝突させず、互いの revision も古くしないため（card.CardNameOwnerTag と同じ）
func NPCDeckNameOwnerTag(npcDeckID ID) domain.Tag {
	return domain.NewTag(npcDeckNameOwnerTagType, domain.NewTagValue(strconv.FormatInt(npcDeckID.Int64(), 10)))
}
