package board

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	boardLayoutSpecTagType       = domain.NewTagType("BoardLayoutSpecTag")
	boardDefaultRulesSpecTagType = domain.NewTagType("BoardDefaultRulesSpecTag")
	boardLifecycleTagType        = domain.NewTagType("BoardLifecycleTag")
	boardNameTagType             = domain.NewTagType("BoardNameTag")
	boardNameOwnerTagType        = domain.NewTagType("BoardNameOwnerTag")
)

// ボード 1 つのレイアウト（大きさ・マス・つながり・対）の判断の境界。既定のルールと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#226 の決定 C）
func BoardLayoutSpecTag(boardID ID) domain.Tag {
	return domain.NewTag(boardLayoutSpecTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// ボード 1 つの既定のルールの判断の境界
func BoardDefaultRulesSpecTag(boardID ID) domain.Tag {
	return domain.NewTag(boardDefaultRulesSpecTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// ボード 1 つのライフサイクルの状態（準備中・公開中・使用不可）の判断の境界
func BoardLifecycleTag(boardID ID) domain.Tag {
	return domain.NewTag(boardLifecycleTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.CardNameTag と同じ理由）
func BoardNameTag(name Name) domain.Tag {
	return domain.NewTag(boardNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つのボードが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分ける理由は card.CardNameOwnerTag と同じ
func BoardNameOwnerTag(boardID ID) domain.Tag {
	return domain.NewTag(boardNameOwnerTagType, domain.NewTagValue(strconv.FormatInt(boardID.Int64(), 10)))
}
