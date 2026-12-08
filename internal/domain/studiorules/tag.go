package studiorules

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	studioRulesTagType     = domain.NewTagType("StudioRulesTag")
	studioRulesNameTagType = domain.NewTagType("StudioRulesNameTag")
)

// 値を問わず種類だけで読むのは、既定のルールを登録するかの起動時の判断（一度でも登録したか）だけ
func StudioRulesTagType() domain.TagType {
	return studioRulesTagType
}

// ルール 1 つの判断の境界
func StudioRulesTag(studioRulesID ID) domain.Tag {
	return domain.NewTag(studioRulesTagType, domain.NewTagValue(strconv.FormatInt(studioRulesID.Int64(), 10)))
}

// 名前の名簿の判断の境界。比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）。
// メールアドレスと違い、隠す値ではないのでハッシュにしない
func StudioRulesNameTag(name Name) domain.Tag {
	return domain.NewTag(studioRulesNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}
