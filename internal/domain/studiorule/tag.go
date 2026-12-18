package studiorule

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	lifecycleTagType = domain.NewTagType("StudioRuleLifecycleTag")
	boardSpecTagType = domain.NewTagType("StudioRuleBoardSpecTag")
	nameTagType      = domain.NewTagType("StudioRuleNameTag")
)

// 値を問わず種類だけで読むのは、既定のルールを登録するかの起動時の判断（一度でも登録したか）だけ
func LifecycleTagType() domain.TagType {
	return lifecycleTagType
}

// ルール 1 つのライフサイクルの境界。今は登録だけが付ける
func LifecycleTag(studioRuleID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, studioRuleIDValue(studioRuleID))
}

// ルール 1 つのボードの spec の境界
func BoardSpecTag(studioRuleID ID) domain.Tag {
	return domain.NewTag(boardSpecTagType, studioRuleIDValue(studioRuleID))
}

// 名前の名簿の判断の境界。比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）。
// メールアドレスと違い、隠す値ではないのでハッシュにしない
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

func studioRuleIDValue(studioRuleID ID) domain.TagValue {
	return domain.NewTagValue(strconv.FormatInt(studioRuleID.Int64(), 10))
}
