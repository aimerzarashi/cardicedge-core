package board

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	layoutSpecTagType       = domain.NewTagType("BoardLayoutSpecTag")
	defaultRulesSpecTagType = domain.NewTagType("BoardDefaultRulesSpecTag")
	lifecycleTagType        = domain.NewTagType("BoardLifecycleTag")
	availabilityTagType     = domain.NewTagType("BoardAvailabilityTag")
	publicationTagType      = domain.NewTagType("BoardPublicationTag")
	nameTagType             = domain.NewTagType("BoardNameTag")
	nameOwnerTagType        = domain.NewTagType("BoardNameOwnerTag")
)

// ボード 1 つのレイアウト（大きさ・マス・つながり・対）の判断の境界。既定のルールと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#226 の決定 C）
func LayoutSpecTag(boardID ID) domain.Tag {
	return domain.NewTag(layoutSpecTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// ボード 1 つの既定のルールの判断の境界
func DefaultRulesSpecTag(boardID ID) domain.Tag {
	return domain.NewTag(defaultRulesSpecTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// ボード 1 つのライフサイクルの状態（登録・削除）のタグ
func LifecycleTag(boardID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// ボード 1 つの使用可否のタグ。ライフサイクルと分けるのは、使用可否を変えても編集の画面を古くしないため（core#231）
func AvailabilityTag(boardID ID) domain.Tag {
	return domain.NewTag(availabilityTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// ボード 1 つの公開のタグ。書くのは公開だけ。ほかの面と分けるのは、公開は何度もするので、そのたびに編集の画面を古くしないため（core#231）
func PublicationTag(boardID ID) domain.Tag {
	return domain.NewTag(publicationTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.NameTag と同じ理由）
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つのボードが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分ける理由は card.NameOwnerTag と同じ
func NameOwnerTag(boardID ID) domain.Tag {
	return domain.NewTag(nameOwnerTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}
