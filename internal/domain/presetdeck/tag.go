package presetdeck

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	specTagType         = domain.NewTagType("PresetDeckSpecTag")
	lifecycleTagType    = domain.NewTagType("PresetDeckLifecycleTag")
	availabilityTagType = domain.NewTagType("PresetDeckAvailabilityTag")
	publicationTagType  = domain.NewTagType("PresetDeckPublicationTag")
	nameTagType         = domain.NewTagType("PresetDeckNameTag")
	nameOwnerTagType    = domain.NewTagType("PresetDeckNameOwnerTag")
)

// プリセットデッキ 1 つの性能（カードの構成）の判断の境界。ライフサイクルの状態と分ける理由は card.SpecTag と同じ
func SpecTag(presetDeckID ID) domain.Tag {
	return domain.NewTag(specTagType, domain.NewTagValue(strconv.FormatInt(presetDeckID.Int64(), 10)))
}

// プリセットデッキ 1 つのライフサイクルの状態（登録・削除）のタグ
func LifecycleTag(presetDeckID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, domain.NewTagValue(strconv.FormatInt(presetDeckID.Int64(), 10)))
}

// プリセットデッキ 1 つの使用可否のタグ。ライフサイクルと分けるのは、使用可否を変えても編集の画面を古くしないため（core#231）
func AvailabilityTag(presetDeckID ID) domain.Tag {
	return domain.NewTag(availabilityTagType, domain.NewTagValue(strconv.FormatInt(presetDeckID.Int64(), 10)))
}

// プリセットデッキ 1 つの公開のタグ。書くのは公開だけ。ほかの面と分けるのは、公開は何度もするので、そのたびに編集の画面を古くしないため（core#231）
func PublicationTag(presetDeckID ID) domain.Tag {
	return domain.NewTag(publicationTagType, domain.NewTagValue(strconv.FormatInt(presetDeckID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.NameTag と同じ理由）
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つのプリセットデッキが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分けるのは、枚数・状態の変更と
// 名前の変更を衝突させず、互いの revision も古くしないため（card.NameOwnerTag と同じ）
func NameOwnerTag(presetDeckID ID) domain.Tag {
	return domain.NewTag(nameOwnerTagType, domain.NewTagValue(strconv.FormatInt(presetDeckID.Int64(), 10)))
}
