package studiorule

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	studioRuleLifecycleTagType = domain.NewTagType("StudioRuleLifecycleTag")
	studioRuleBoardSpecTagType = domain.NewTagType("StudioRuleBoardSpecTag")
	studioRuleNameTagType      = domain.NewTagType("StudioRuleNameTag")
)

// 値を問わず種類だけで読むのは、既定のルールを登録するかの起動時の判断（一度でも登録したか）だけ
func StudioRuleLifecycleTagType() domain.TagType {
	return studioRuleLifecycleTagType
}

// ルール 1 つのライフサイクルの境界。今は登録だけが付ける
func StudioRuleLifecycleTag(studioRuleID ID) domain.Tag {
	return domain.NewTag(studioRuleLifecycleTagType, studioRuleIDValue(studioRuleID))
}

// ルール 1 つのボードの spec の境界
func StudioRuleBoardSpecTag(studioRuleID ID) domain.Tag {
	return domain.NewTag(studioRuleBoardSpecTagType, studioRuleIDValue(studioRuleID))
}

// 名前の名簿の判断の境界。比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）。
// メールアドレスと違い、隠す値ではないのでハッシュにしない
func StudioRuleNameTag(name Name) domain.Tag {
	return domain.NewTag(studioRuleNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

func studioRuleIDValue(studioRuleID ID) domain.TagValue {
	return domain.NewTagValue(strconv.FormatInt(studioRuleID.Int64(), 10))
}
