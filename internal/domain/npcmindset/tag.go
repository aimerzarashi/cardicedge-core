package npcmindset

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	npcMindsetActionWeightsSpecTagType    = domain.NewTagType("NPCMindsetActionWeightsSpecTag")
	npcMindsetCriterionWeightsSpecTagType = domain.NewTagType("NPCMindsetCriterionWeightsSpecTag")
	npcMindsetLifecycleTagType            = domain.NewTagType("NPCMindsetLifecycleTag")
	npcMindsetNameTagType                 = domain.NewTagType("NPCMindsetNameTag")
	npcMindsetNameOwnerTagType            = domain.NewTagType("NPCMindsetNameOwnerTag")
)

// 思考パターン 1 つの行動の種類ごとの重みの判断の境界。採点基準ごとの重みと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#226 の決定 C）
func NPCMindsetActionWeightsSpecTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(npcMindsetActionWeightsSpecTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 思考パターン 1 つの採点基準ごとの重みの判断の境界
func NPCMindsetCriterionWeightsSpecTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(npcMindsetCriterionWeightsSpecTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 思考パターン 1 つのライフサイクルの状態（準備中・公開中・使用不可）の判断の境界
func NPCMindsetLifecycleTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(npcMindsetLifecycleTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.CardNameTag と同じ理由）
func NPCMindsetNameTag(name Name) domain.Tag {
	return domain.NewTag(npcMindsetNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つの思考パターンが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分ける理由は card.CardNameOwnerTag と同じ
func NPCMindsetNameOwnerTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(npcMindsetNameOwnerTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}
