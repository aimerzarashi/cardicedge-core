package npcmindset

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	actionWeightsSpecTagType    = domain.NewTagType("NPCMindsetActionWeightsSpecTag")
	criterionWeightsSpecTagType = domain.NewTagType("NPCMindsetCriterionWeightsSpecTag")
	lifecycleTagType            = domain.NewTagType("NPCMindsetLifecycleTag")
	availabilityTagType         = domain.NewTagType("NPCMindsetAvailabilityTag")
	publicationTagType          = domain.NewTagType("NPCMindsetPublicationTag")
	nameTagType                 = domain.NewTagType("NPCMindsetNameTag")
	nameOwnerTagType            = domain.NewTagType("NPCMindsetNameOwnerTag")
)

// 思考パターン 1 つの行動の種類ごとの重みの判断の境界。採点基準ごとの重みと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#226 の決定 C）
func ActionWeightsSpecTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(actionWeightsSpecTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 思考パターン 1 つの採点基準ごとの重みの判断の境界
func CriterionWeightsSpecTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(criterionWeightsSpecTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 思考パターン 1 つのライフサイクルの状態（登録・削除）のタグ
func LifecycleTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 思考パターン 1 つの使用可否のタグ。ライフサイクルと分けるのは、使用可否を変えても編集の画面を古くしないため（core#231）
func AvailabilityTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(availabilityTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 思考パターン 1 つの公開のタグ。書くのは公開だけ。ほかの面と分けるのは、公開は何度もするので、そのたびに編集の画面を古くしないため（core#231）
func PublicationTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(publicationTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.NameTag と同じ理由）
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つの思考パターンが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分ける理由は card.NameOwnerTag と同じ
func NameOwnerTag(npcMindsetID ID) domain.Tag {
	return domain.NewTag(nameOwnerTagType, domain.NewTagValue(strconv.FormatInt(npcMindsetID.Int64(), 10)))
}
